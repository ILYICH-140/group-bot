package config

import "errors"

var (
	ErrReadFile   = errors.New("read config file")
	ErrParseYAML  = errors.New("parse config yaml")
	ErrValidation = errors.New("validate config")
)
