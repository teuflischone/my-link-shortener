package main

import (
	"flag"
	"html/template"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"my-link-shortener/internal/handlers"
	"my-link-shortener/internal/storage"

	"github.com/BurntSushi/toml"
)

var configPath = flag.String("config", "", "Path to *.toml config.")
var urlStorageKind = flag.String("url-storage", "map", "Set how to store URLs.")
var uriLength = flag.Int("uri-length", 8, "Length of randomly generated URI.")
var ttl = flag.Int64("ttl", 3600, "URI's time to live.")
var host = flag.String("host", "localhost", "Address to listen.")
var port = flag.Int("port", 8080, "Port to listen.")
var hostname = flag.String("hostname", "", "Force host name definition for URL building.")
var boltDatabase = flag.String("bolt-db", "url-storage-bolt.db", "Path to Bolt DB database file.")

type Config struct {
	Host string
	Port int

	ExpiringTime time.Duration `toml:"expiring_time"`
	HostName     string        `toml:"host_name"`
	UriLength    int           `toml:"uri_length"`
	UrlStorage   string        `toml:"url_storage"`

	Bolt struct {
		Database string `toml:"database"`
	} `toml:"bolt-storage"`
}

var config Config
var store storage.Storage

func ReadConfig(path string) Config {
	cfg := Config{
		Host:         *host,
		Port:         *port,
		HostName:     *hostname,
		ExpiringTime: time.Duration(*ttl) * time.Second,
		UriLength:    *uriLength,
		UrlStorage:   *urlStorageKind,
	}
	cfg.Bolt.Database = *boltDatabase

	if len(path) == 0 {
		return cfg
	}

	if _, err := os.Stat(path); err != nil {
		log.Fatal("Config file missing: ", path)
	}

	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		log.Fatal(err)
	}

	if cfg.ExpiringTime <= 0 {
		log.Println("TTL is set to store URLs forever")
	}

	return cfg
}

func NewStorage(cfg *Config) storage.Storage {
	switch cfg.UrlStorage {
	case "map":
		return storage.NewMemoryStore(cfg.ExpiringTime, cfg.UriLength)
	case "bolt":
		store, err := storage.NewStore(cfg.ExpiringTime, cfg.UriLength, cfg.Bolt.Database)
		if err != nil {
			log.Fatal(err)
		}
		return store
	default:
		log.Fatalf("Unknown storage type: %s", cfg.UrlStorage)
		return nil
	}
}

func main() {
	flag.Parse()
	log.Println("Link Shortener")

	config = ReadConfig(*configPath)
	store = NewStorage(&config)

	tplIndex := template.Must(template.ParseFiles("templates/index.html"))
	h := handlers.NewHandler(store, tplIndex, config.ExpiringTime)

	mux := http.NewServeMux()
	mux.HandleFunc("/shorten/", h.ShortenHandler)
	mux.HandleFunc("/", h.ExpandHandler)

	server := &http.Server{
		Addr:    config.Host + ":" + strconv.Itoa(config.Port),
		Handler: mux,
	}

	log.Fatal(server.ListenAndServe())
}
