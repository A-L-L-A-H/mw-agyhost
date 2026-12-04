package daemon

import "context"

func Start(ctx context.Context, s *Server) error {
	return s.Start(ctx)
}

func Stop(s *Server) error {
	return s.Stop()
}
