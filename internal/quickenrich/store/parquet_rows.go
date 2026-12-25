package store

import (
	"errors"
	"runtime"
	"slices"
	"sync"

	"github.com/parquet-go/parquet-go"
)

const (
	batchRows  = 256
	batchBytes = 1 << 20
)

type rowBatch struct {
	lines [][]byte
	size  int
	rows  []parquet.Row
	err   error
	done  chan struct{}
}

func newRowBatch() *rowBatch {
	return &rowBatch{done: make(chan struct{})}
}

type rowPipeline struct {
	table   *table
	current *rowBatch
	work    chan *rowBatch
	ordered chan *rowBatch
	failed  chan struct{}
	stopped chan struct{}
	err     error
	workers sync.WaitGroup
}

func newRowPipeline(table *table, consume func([]parquet.Row) error) *rowPipeline {
	count := runtime.GOMAXPROCS(0)
	p := &rowPipeline{
		table:   table,
		current: newRowBatch(),
		work:    make(chan *rowBatch, count),
		ordered: make(chan *rowBatch, 2*count),
		failed:  make(chan struct{}),
		stopped: make(chan struct{}),
	}
	for range count {
		p.workers.Go(p.decode)
	}
	go p.consume(consume)
	return p
}

func (p *rowPipeline) decode() {
	for batch := range p.work {
		batch.rows = make([]parquet.Row, 0, len(batch.lines))
		for _, line := range batch.lines {
			row, err := p.table.row(line)
			if err != nil {
				batch.err = err
				break
			}
			batch.rows = append(batch.rows, row)
		}
		close(batch.done)
	}
}

func (p *rowPipeline) consume(write func([]parquet.Row) error) {
	defer close(p.stopped)
	for batch := range p.ordered {
		<-batch.done
		if p.err != nil {
			continue
		}
		if err := batch.err; err != nil {
			p.fail(err)
			continue
		}
		if err := write(batch.rows); err != nil {
			p.fail(err)
		}
	}
}

func (p *rowPipeline) fail(err error) {
	p.err = err
	close(p.failed)
}

func (p *rowPipeline) add(line []byte) error {
	p.current.lines = append(p.current.lines, slices.Clone(line))
	p.current.size += len(line)
	if len(p.current.lines) < batchRows && p.current.size < batchBytes {
		return nil
	}
	return p.dispatch()
}

func (p *rowPipeline) dispatch() error {
	select {
	case <-p.failed:
		return errors.New("store: conversion stopped")
	default:
	}
	batch := p.current
	p.current = newRowBatch()
	p.ordered <- batch
	p.work <- batch
	return nil
}

func (p *rowPipeline) close() error {
	if len(p.current.lines) > 0 {
		p.dispatch()
	}
	close(p.work)
	close(p.ordered)
	p.workers.Wait()
	<-p.stopped
	return p.err
}
