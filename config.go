package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is the on-disk configuration (config.yaml).
type Config struct {
	Listen     ListenConfig `yaml:"listen"`
	Title      string       `yaml:"title"`
	ShowHidden bool         `yaml:"show_hidden"`
	Zip        ZipConfig    `yaml:"zip"`
	Shares     []*Share     `yaml:"shares"`
}

type ListenConfig struct {
	Address string `yaml:"address"`
	Port    int    `yaml:"port"`
}

type ZipConfig struct {
	// Compression is "deflate" (smaller) or "store" (no compression, fastest).
	Compression string `yaml:"compression"`
	// Level is the deflate level, 1 (fastest) to 9 (smallest).
	Level int `yaml:"level"`
}

// Share is a directory exposed at the root of the file server as /<Name>.
type Share struct {
	Name string `yaml:"name"`
	Path string `yaml:"path"`

	root string // absolute, symlink-resolved Path
}

func LoadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg := &Config{
		Listen: ListenConfig{Address: "0.0.0.0", Port: 8080},
		Title:  "Files",
		Zip:    ZipConfig{Compression: "deflate", Level: 5},
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(cfg); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return cfg, cfg.validate()
}

func (c *Config) validate() error {
	if c.Listen.Port < 1 || c.Listen.Port > 65535 {
		return fmt.Errorf("listen.port %d out of range", c.Listen.Port)
	}
	switch c.Zip.Compression {
	case "deflate", "store":
	default:
		return fmt.Errorf("zip.compression must be \"deflate\" or \"store\", got %q", c.Zip.Compression)
	}
	if c.Zip.Level < 1 || c.Zip.Level > 9 {
		return fmt.Errorf("zip.level must be 1-9, got %d", c.Zip.Level)
	}
	if len(c.Shares) == 0 {
		return errors.New("no shares configured")
	}
	seen := map[string]bool{}
	for i, s := range c.Shares {
		if s == nil || s.Path == "" {
			return fmt.Errorf("shares[%d]: path is required", i)
		}
		abs, err := filepath.Abs(s.Path)
		if err != nil {
			return fmt.Errorf("shares[%d]: %w", i, err)
		}
		root, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return fmt.Errorf("shares[%d]: %w", i, err)
		}
		fi, err := os.Stat(root)
		if err != nil {
			return fmt.Errorf("shares[%d]: %w", i, err)
		}
		if !fi.IsDir() {
			return fmt.Errorf("shares[%d]: %s is not a directory", i, s.Path)
		}
		s.root = root
		if s.Name == "" {
			s.Name = filepath.Base(root)
		}
		if s.Name == "." || s.Name == ".." || s.Name == "/" || strings.ContainsAny(s.Name, `/\`) {
			return fmt.Errorf("shares[%d]: invalid name %q", i, s.Name)
		}
		if seen[s.Name] {
			return fmt.Errorf("shares[%d]: duplicate name %q", i, s.Name)
		}
		seen[s.Name] = true
	}
	return nil
}
