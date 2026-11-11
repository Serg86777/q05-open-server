// q05-link listens on the board's localhost. Port 8000 answers the factory
// token calls locally and forwards getCanSetting. Port 9961 terminates TLS and opens a new one upstream.
// If that MQTT session stays quiet, the process stops wttspClient so the
// board monitor starts it again. It does not talk to Redis, CAN, or other
// car processes.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"sync"
	"time"

	"q05/internal/token"
)

// The board resolver cannot look up a literal IP and uses 0.0.0.0, so MQTT
// lands on the local forwarder. Token answers never leave the car.
const (
	boardBrokerURL  = "192.168.100.110"
	boardBrokerPort = "9961"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: q05-link run | install | restore | fingerprint | net")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "run":
		if err := run(defaultDir); err != nil {
			log.Fatal(err)
		}
	case "install":
		fs := flag.NewFlagSet("install", flag.ExitOnError)
		host := fs.String("host", "", "server name")
		token := fs.Int("token-port", 8000, "token port on the server")
		mqtt := fs.Int("mqtt-port", 9961, "mqtt port on the server")
		issuePort := fs.Int("issue-port", 8443, "certificate port on the server")
		ca := fs.String("ca", "", "CA file to store for this car")
		_ = fs.Parse(os.Args[2:])
		if err := install(defaultDir, *host, *token, *mqtt, *issuePort, *ca); err != nil {
			log.Fatal(err)
		}
	case "restore":
		if err := restore(defaultDir); err != nil {
			log.Fatal(err)
		}
	case "fingerprint":
		fp, err := clientFingerprint()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(fp)
	case "net":
		fs := flag.NewFlagSet("net", flag.ExitOnError)
		apn := fs.String("apn", "", "APN name for both data profiles")
		revert := fs.Bool("restore", false, "restore the original wtnetwork and APN values")
		_ = fs.Parse(os.Args[2:])
		if *revert {
			if *apn != "" {
				log.Fatal("use either --apn or --restore")
			}
			if err := revertNet(defaultDir); err != nil {
				log.Fatal(err)
			}
			break
		}
		if err := activateNet(defaultDir, *apn); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatalf("unknown command %s", os.Args[1])
	}
}

type forward struct {
	name     string
	listen   string
	dial     string
	watch    *linkWatch
	protocol string
}

func run(dir string) error {
	cfg, err := readConf(dir)
	if err != nil {
		return err
	}
	for {
		if err := ensureIssued(dir, cfg); err != nil {
			log.Printf("certificate: %v", err)
			time.Sleep(5 * time.Second)
			continue
		}
		break
	}
	watch := newLinkWatch(restartCloudClient)
	go watch.loop()
	jobs := []forward{
		{name: "mqtt", listen: "127.0.0.1:9961", dial: fmt.Sprintf("%s:%d", cfg.Host, cfg.MQTTPort), watch: watch, protocol: "q05-commands"},
		{name: "mqtt-data", listen: "127.0.0.1:9962", dial: fmt.Sprintf("%s:%d", cfg.Host, cfg.MQTTPort), protocol: "q05-data"},
	}
	errc := make(chan error, len(jobs)+1)
	go func() {
		errc <- serveToken("127.0.0.1:8000", dir, cfg)
	}()
	for _, job := range jobs {
		go func(job forward) {
			if job.protocol != "" {
				errc <- serveMQTT(dir, job)
				return
			}
			errc <- serve(job)
		}(job)
	}
	return <-errc
}

func boardToken(dir string, cfg conf) (http.Handler, error) {
	tlsCfg, err := upstreamTLS(dir)
	if err != nil {
		return nil, err
	}
	local := token.Handler(boardBrokerURL, boardBrokerPort)
	target := &url.URL{Scheme: "https", Host: net.JoinHostPort(cfg.Host, fmt.Sprint(cfg.IssuePort))}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = &http.Transport{Proxy: nil, TLSClientConfig: tlsCfg, DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext, ResponseHeaderTimeout: 30 * time.Second}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token.IsCanSetting(r.URL.Path) {
			r.URL.Path = "/v1/getCanSetting"
			r.URL.RawPath = ""
			proxy.ServeHTTP(w, r)
			return
		}
		local.ServeHTTP(w, r)
	}), nil
}

func serveToken(addr, dir string, cfg conf) error {
	handler, err := boardToken(dir, cfg)
	if err != nil {
		return err
	}
	ln, err := listenRetry("token", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	log.Printf("token listening %s", addr)
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	return srv.Serve(ln)
}

func listenRetry(name, addr string) (net.Listener, error) {
	for {
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, nil
		}
		logLimited(name, "listen "+addr+": "+err.Error())
		time.Sleep(5 * time.Second)
	}
}

func serve(job forward) error {
	ln, err := listenRetry(job.name, job.listen)
	if err != nil {
		return err
	}
	defer ln.Close()
	log.Printf("%s listening %s -> %s", job.name, job.listen, job.dial)
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go bridge(job, conn)
	}
}

func bridge(job forward, local net.Conn) {
	defer local.Close()
	remote, err := (&net.Dialer{Timeout: 10 * time.Second}).Dial("tcp", job.dial)
	if err != nil {
		logLimited(job.name, "dial "+job.dial+": "+err.Error())
		return
	}
	bridgePair(local, remote)
}

func bridgePair(local, remote net.Conn) {
	defer remote.Close()
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(remote, local)
		_ = remote.Close()
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(local, remote)
		_ = local.Close()
		done <- struct{}{}
	}()
	<-done
}

var (
	logMu   sync.Mutex
	logLast = map[string]time.Time{}
)

func logLimited(key, msg string) {
	logMu.Lock()
	defer logMu.Unlock()
	if time.Since(logLast[key]) < 10*time.Second {
		return
	}
	logLast[key] = time.Now()
	log.Printf("%s %s", key, msg)
}
