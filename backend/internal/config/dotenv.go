package config

import (
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

// LoadDotEnv loads the nearest .env, looking in the working directory and then
// its parents (so it works from backend/ and from the repo root). It is for
// local development only:
//
//   - variables already in the environment win over the file;
//   - it does nothing when APP_ENV=production is set in the real environment.
//
// It returns the path loaded, or "" when there is none.
func LoadDotEnv() (string, error) {
	if os.Getenv("APP_ENV") == envProduction {
		return "", nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		path := filepath.Join(dir, ".env")
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, godotenv.Load(path)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
}
