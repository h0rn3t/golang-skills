package shares

import (
	"context"
	"errors"
)

// ExportJob asks the exporter to bundle documents of one tenant.
type ExportJob struct {
	Tenant string
	IDs    []string
}

// Exporter turns export jobs into bundles: Out receives the tenant and the
// documents found, in the order asked; an unknown ID is skipped.
type Exporter struct {
	Store *Store
	Out   func(tenant string, docs []Doc) error
}

// Run handles jobs until ctx is done or jobs is closed.
func (e *Exporter) Run(ctx context.Context, jobs <-chan ExportJob) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case job, ok := <-jobs:
			if !ok {
				return nil
			}
			if err := e.handle(job); err != nil {
				return err
			}
		}
	}
}

func (e *Exporter) handle(job ExportJob) error {
	docs := make([]Doc, 0, len(job.IDs))
	for _, id := range job.IDs {
		doc, err := e.Store.DocByID(id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		docs = append(docs, doc)
	}
	return e.Out(job.Tenant, docs)
}
