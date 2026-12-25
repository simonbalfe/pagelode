package config

import (
	"flag"

	"github.com/simonbalfe/pagelode/internal/quickenrich/store"
)

func FormatFlag(flags *flag.FlagSet, configuration *Config) {
	flags.Func("format", "output format: jsonl or parquet (PAGELODE_FORMAT, default "+string(configuration.Format)+")", func(raw string) error {
		format, err := store.ParseFormat(raw)
		if err != nil {
			return err
		}
		configuration.Format = format
		return nil
	})
}
