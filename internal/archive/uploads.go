package archive

import (
	"context"
	"errors"
	"os"
	"sync"
)

const parallelUploads = 4

type uploads struct {
	ctx     context.Context
	cancel  context.CancelFunc
	objects Objects
	slots   chan struct{}
	group   sync.WaitGroup
	mutex   sync.Mutex
	failure error
}

func newUploads(ctx context.Context, objects Objects) *uploads {
	child, cancel := context.WithCancel(ctx)
	return &uploads{ctx: child, cancel: cancel, objects: objects, slots: make(chan struct{}, parallelUploads)}
}

func (u *uploads) put(key string, path string, remove bool) error {
	select {
	case u.slots <- struct{}{}:
	case <-u.ctx.Done():
		return u.ctx.Err()
	}
	if err := u.ctx.Err(); err != nil {
		<-u.slots
		return err
	}
	u.group.Go(func() {
		defer func() { <-u.slots }()
		err := u.objects.PutFile(u.ctx, key, path)
		if err == nil && remove {
			err = os.Remove(path)
		}
		if err != nil {
			u.fail(err)
		}
	})
	return nil
}

func (u *uploads) fail(err error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if u.failure == nil {
		u.failure = err
		u.cancel()
	}
}

func (u *uploads) wait() error {
	u.group.Wait()
	u.cancel()
	return u.failure
}

func together(ctx context.Context, steps ...func(context.Context) error) error {
	shared, cancel := context.WithCancel(ctx)
	defer cancel()
	failures := make([]error, len(steps))
	var group sync.WaitGroup
	for index, step := range steps {
		group.Go(func() {
			if failures[index] = step(shared); failures[index] != nil {
				cancel()
			}
		})
	}
	group.Wait()
	return errors.Join(failures...)
}
