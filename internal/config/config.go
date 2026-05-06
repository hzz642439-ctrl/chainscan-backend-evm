package config

type Config struct {
    // ... 其他配置 (DB, Redis等)
    Verifier struct {
        URL string `yaml:"url"`
    } `yaml:"verifier"`
}