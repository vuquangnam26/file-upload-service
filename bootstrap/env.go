package bootstrap

import (
	"log"

	"github.com/spf13/viper"
)

type Env struct {
	AppEnv                 string `mapstructure:"APP_ENV"`
	ServerAddress          string `mapstructure:"SERVER_ADDRESS"`
	ContextTimeout         int    `mapstructure:"CONTEXT_TIMEOUT"`
	DBDriver               string `mapstructure:"DB_DRIVER"`
	DBHost                 string `mapstructure:"DB_HOST"`
	DBPort                 string `mapstructure:"DB_PORT"`
	DBUser                 string `mapstructure:"DB_USER"`
	DBPass                 string `mapstructure:"DB_PASS"`
	DBName                 string `mapstructure:"DB_NAME"`
	AccessTokenExpiryHour  int    `mapstructure:"ACCESS_TOKEN_EXPIRY_HOUR"`
	RefreshTokenExpiryHour int    `mapstructure:"REFRESH_TOKEN_EXPIRY_HOUR"`
	AccessTokenSecret      string `mapstructure:"ACCESS_TOKEN_SECRET"`
	RefreshTokenSecret     string `mapstructure:"REFRESH_TOKEN_SECRET"`

	// MinIO
	MinioEndpoint string `mapstructure:"MINIO_ENDPOINT"`
	MinioUser     string `mapstructure:"MINIO_ROOT_USER"`
	MinioPassword string `mapstructure:"MINIO_ROOT_PASSWORD"`
	MinioUseSSL   bool   `mapstructure:"MINIO_USE_SSL"`
	MinioBucket   string `mapstructure:"MINIO_BUCKET"`

	// ClamAV
	ClamAVHost string `mapstructure:"CLAMAV_HOST"`
	ClamAVPort string `mapstructure:"CLAMAV_PORT"`

	// Kafka
	KafkaBrokers           []string `mapstructure:"KAFKA_BROKERS"`
	KafkaGroupID           string   `mapstructure:"KAFKA_GROUP_ID"`
	KafkaTopicFileUploaded string   `mapstructure:"KAFKA_TOPIC_FILE_UPLOADED"`
	KafkaTopicProcessed    string   `mapstructure:"KAFKA_TOPIC_FILE_PROCESSED"`

	// Kafka Workers
	KafkaGroupVirusScan   string `mapstructure:"KAFKA_GROUP_VIRUS_SCAN"`
	KafkaTopicFileScanned string `mapstructure:"KAFKA_TOPIC_FILE_SCANNED"`

	// Kafka Thumbnail Worker
	KafkaGroupThumbnail     string `mapstructure:"KAFKA_GROUP_THUMBNAIL"`
	KafkaTopicThumbnailDone string `mapstructure:"KAFKA_TOPIC_THUMBNAIL_DONE"`
	ThumbnailWidth          int    `mapstructure:"THUMBNAIL_WIDTH"`
	ThumbnailHeight         int    `mapstructure:"THUMBNAIL_HEIGHT"`

	// OCR Worker
	OCRServerEndpoint string `mapstructure:"OCR_SERVER_ENDPOINT"`
	KafkaGroupOCR     string `mapstructure:"KAFKA_GROUP_OCR"`
	KafkaTopicOCRDone string `mapstructure:"KAFKA_TOPIC_OCR_DONE"`
}

func NewEnv() *Env {
	env := Env{}
	viper.SetConfigFile(".env")

	// 2. Automatically read matching environment variables (Docker / K8s / OS env)
	viper.AutomaticEnv()
	// 3. Set default values in case environment variables are missing
	viper.SetDefault("APP_ENV", "development")
	viper.SetDefault("SERVER_ADDRESS", ":8080")
	viper.SetDefault("CONTEXT_TIMEOUT", 10)
	viper.SetDefault("DB_DRIVER", "postgres")
	viper.SetDefault("MINIO_BUCKET", "file-uploads")
	viper.SetDefault("MINIO_USE_SSL", false)
	viper.SetDefault("KAFKA_GROUP_ID", "file-upload-service")
	viper.SetDefault("KAFKA_BROKERS", []string{"localhost:9092"})
	viper.SetDefault("KAFKA_TOPIC_FILE_UPLOADED", "file.uploaded")
	viper.SetDefault("KAFKA_TOPIC_FILE_PROCESSED", "file.processed")
	viper.SetDefault("CLAMAV_HOST", "localhost")
	viper.SetDefault("CLAMAV_PORT", "3310")
	viper.SetDefault("KAFKA_GROUP_VIRUS_SCAN", "virus-scan-worker")
	viper.SetDefault("KAFKA_TOPIC_FILE_SCANNED", "file.scanned")
	viper.SetDefault("KAFKA_GROUP_THUMBNAIL", "thumbnail-worker")
	viper.SetDefault("KAFKA_TOPIC_THUMBNAIL_DONE", "file.thumbnail.done")
	viper.SetDefault("THUMBNAIL_WIDTH", 300)
	viper.SetDefault("THUMBNAIL_HEIGHT", 300)
	viper.SetDefault("OCR_SERVER_ENDPOINT", "http://localhost:8082")
	viper.SetDefault("KAFKA_GROUP_OCR", "ocr-worker")
	viper.SetDefault("KAFKA_TOPIC_OCR_DONE", "file.ocr.done")
	// 4. Read .env file if available (does not crash if missing, supports Docker/K8s deployment)
	if err := viper.ReadInConfig(); err != nil {
		log.Printf("[INFO] No .env file found, using system environment variables: %v", err)
	} else {
		log.Printf("[INFO] Loaded configuration from .env file: %s", viper.ConfigFileUsed())
	}
	// 5. Unmarshal into struct
	if err := viper.Unmarshal(&env); err != nil {
		log.Fatalf("Failed to unmarshal env configuration: %v", err)
	}
	if env.AppEnv == "development" {
		log.Println("[INFO] Application is running in DEVELOPMENT mode")
	}
	return &env

}
