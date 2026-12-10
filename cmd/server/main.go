package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
	"strings"

	"q05/internal/bot"
	"q05/internal/config"
	"q05/internal/fleet"
	"q05/internal/httpapi"
	"q05/internal/mqtt"
	"q05/internal/notify"
	"q05/internal/store"
	"q05/internal/telegrambot"
	"q05/internal/token"
	"q05/internal/vehicle"
)

func main() {
	cfgPath := flag.String("config", "config.json", "path to config json")
	flag.Parse()
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if cfg.CommandTopic == "" {
		cfg.CommandTopic = "$vdp/40001"
	}
	if cfg.HTTP == "" {
		cfg.HTTP = "127.0.0.1:9962"
	}
	config.ApplyRuntimeEnv(&cfg)
	config.FillIssue(&cfg)
	cfg.PublicURL = strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")

	var db store.Store
	if cfg.DatabaseURL != "" {
		if cfg.PublicURL == "" || cfg.BotToken == "" {
			log.Fatal("database_url requires public_url and bot_token")
		}
		db, err = store.Open(context.Background(), cfg.DatabaseURL)
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("database ready")
	}

	mqttSrv := &mqtt.Server{
		CommandTopic:      cfg.CommandTopic,
		AllowFingerprints: cfg.AllowFingerprints,
		DBMode:            db != nil,
	}

	var fleetSvc *fleet.Service
	var maxBot *bot.Bot
	var telegramBot *telegrambot.Bot
	if db != nil {
		fleetSvc = fleet.New(db, mqttSrv, cfg.CommandTopic, nil)
		maxBot = bot.New(fleetSvc, db, cfg.MaxToken, cfg.MaxBot)
		telegramBot = telegrambot.New(maxBot, cfg.TelegramToken, cfg.TelegramBot, cfg.PublicURL)
	}

	cert, err := tls.LoadX509KeyPair(cfg.ServerCert, cfg.ServerKey)
	if err != nil {
		log.Fatal(err)
	}
	caPath := cfg.ClientCA
	if caPath == "" {
		if _, statErr := os.Stat(cfg.CACert); statErr == nil {
			caPath = cfg.CACert
		}
	}
	clientCAs, err := mqtt.LoadClientCAs(caPath)
	if err != nil {
		log.Fatal(err)
	}
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequestClientCert,
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{mqtt.ProtocolCommands, mqtt.ProtocolData},
	}
	if clientCAs != nil {
		tlsCfg.ClientCAs = clientCAs
		tlsCfg.ClientAuth = tls.RequireAndVerifyClientCert
	} else if db != nil {
		tlsCfg.ClientAuth = tls.RequireAnyClientCert
	}
	ln, err := tls.Listen("tcp", cfg.Listen, tlsCfg)
	if err != nil {
		log.Fatal(err)
	}
	go mqttSrv.Serve(ln)
	if fleetSvc != nil {
		go fleetSvc.RunHolds(context.Background())
		if pg, ok := db.(*store.PG); ok && cfg.PushPublic != "" && cfg.PushPrivate != "" {
			push := notify.Push{Public: cfg.PushPublic, Private: cfg.PushPrivate, Origin: cfg.PublicURL}
			go push.Run(context.Background(), pg, fleetSvc.Online)
		}
	}
	startIssue(cfg, cert)
	log.Printf("mqtt %s topic %s", cfg.Listen, cfg.CommandTopic)
	log.Printf("http %s", cfg.HTTP)
	if maxBot != nil {
		maxBot.Start()
		telegramBot.Start()
	}

	mux := http.NewServeMux()
	if db != nil {
		httpapi.Register(mux, httpapi.Deps{
			PushKey:       cfg.PushPublic,
			Fleet:         fleetSvc,
			Bot:           maxBot,
			DB:            db,
			PublicURL:     cfg.PublicURL,
			BotToken:      cfg.BotToken,
			MaxToken:      cfg.MaxToken,
			TelegramToken: cfg.TelegramToken,
			TelegramBot:   telegramBot,
		})
	} else {
		mux.HandleFunc("GET /", handleTrunkPage)
		mux.HandleFunc("GET /result", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, mqttSrv.Result())
		})
		mux.HandleFunc("GET /dashboard", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, mqttSrv.Dashboard())
		})
		mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, mqttSrv.Status())
		})
		mux.HandleFunc("POST /command", func(w http.ResponseWriter, r *http.Request) {
			var req vehicle.Request
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			result, err := mqttSrv.SendCommand(req)
			if err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			writeJSON(w, result)
		})
	}
	if cfg.TokenListen != "" {
		brokerURL := cfg.BrokerURL
		if brokerURL == "" {
			brokerURL = "192.168.100.110"
		}
		brokerPort := cfg.BrokerPort
		if brokerPort == "" {
			brokerPort = "9961"
		}
		log.Printf("token %s", cfg.TokenListen)
		go func() {
			log.Fatal(http.ListenAndServe(cfg.TokenListen, token.Handler(brokerURL, brokerPort)))
		}()
	}
	log.Fatal(http.ListenAndServe(cfg.HTTP, mux))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
