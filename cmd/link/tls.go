package main

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"
)

// The head unit loads a client certificate and then signs with a key that
// does not match it. Terminating TLS here lets that stack talk to a local
// server that never asks for a certificate, while this process presents the
// matching pair upstream.
func serveMQTT(dir string, job forward) error {
	clientCfg, err := upstreamTLS(dir)
	if err != nil {
		return err
	}
	ln, err := mqttListener(dir, job)
	if err != nil {
		return err
	}
	defer ln.Close()
	logLimited(job.name, "listening "+job.listen+" -> "+job.dial)
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go bridgeUpstream(job, clientCfg, conn)
	}
}

func mqttListener(dir string, job forward) (net.Listener, error) {
	if job.plain {
		return net.Listen("tcp", job.listen)
	}
	serverCfg, err := listenerTLS(dir)
	if err != nil {
		return nil, err
	}
	return tls.Listen("tcp", job.listen, serverCfg)
}

func listenerTLS(dir string) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(filepath.Join(dir, "link.crt"), filepath.Join(dir, "link.key"))
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		ClientAuth:   tls.NoClientCert,
	}, nil
}

func upstreamTLS(dir string) (*tls.Config, error) {
	caPEM, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if err != nil {
		return nil, err
	}
	cfg, err := trustServer(caPEM)
	if err != nil {
		return nil, err
	}
	cert, err := tls.LoadX509KeyPair(filepath.Join(dir, "car.crt"), filepath.Join(dir, "car.key"))
	if err != nil {
		return nil, err
	}
	cfg.Certificates = []tls.Certificate{cert}
	return cfg, nil
}

// trustServer checks that the peer chains to caPEM. The certificate names the
// link addresses, so the DNS name is not part of the check.
func trustServer(caPEM []byte) (*tls.Config, error) {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("ca.crt has no certificate")
	}
	return &tls.Config{
		RootCAs:            pool,
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) == 0 {
				return errors.New("no server certificate")
			}
			leaf, err := x509.ParseCertificate(raw[0])
			if err != nil {
				return err
			}
			intermediates := x509.NewCertPool()
			for _, der := range raw[1:] {
				extra, err := x509.ParseCertificate(der)
				if err != nil {
					return err
				}
				intermediates.AddCert(extra)
			}
			_, err = leaf.Verify(x509.VerifyOptions{Roots: pool, Intermediates: intermediates})
			return err
		},
	}, nil
}

func bridgeUpstream(job forward, cfg *tls.Config, local net.Conn) {
	defer local.Close()
	if job.watch != nil {
		job.watch.begin(time.Now())
		local = job.watch.meter(local)
	}
	clientCfg := cfg.Clone()
	if job.protocol != "" {
		clientCfg.NextProtos = []string{job.protocol}
	}
	remote, err := (&tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: clientCfg}).Dial("tcp", job.dial)
	if err != nil {
		logLimited(job.name, "dial "+job.dial+": "+err.Error())
		return
	}
	if job.protocol != "" && remote.(*tls.Conn).ConnectionState().NegotiatedProtocol != job.protocol {
		logLimited(job.name, "server did not confirm MQTT channel")
		remote.Close()
		return
	}
	bridgePair(local, remote)
}
