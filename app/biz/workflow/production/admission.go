package production

import (
	"context"
	d "media_app/app/biz/domain/production"
)

func (s *Service) Register(ctx context.Context, o string, in d.Declaration) (d.Project, error) {
	if !clean(in.Key, 128) || !clean(in.Root, 1024) || (in.Descriptor == "") == (len(in.Fields) == 0) || len(in.Fields) > 512 || len(in.Descriptor) > 350000 {
		return d.Project{}, invalid
	}
	return s.Store.Save(ctx, o, d.Project{Kind: "admission", Name: in.Key, Status: "registering", Registration: &in})
}
func (s *Service) RetryRegistration(ctx context.Context, o string, in Lookup) (d.Project, error) {
	p, err := s.Store.Get(ctx, o, in.ID, 0)
	if err != nil {
		return p, err
	}
	if p.Kind != "admission" || p.Status != "failed" || p.Revision != in.Revision {
		return p, stale
	}
	p.Error = ""
	p.Status = "registering"
	return s.Store.Save(ctx, o, p)
}
