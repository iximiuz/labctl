package ssh

import "net"

// Listen asks the SSH server to listen on its side (as in ssh -R): the
// connections made to the address there come out of the returned listener.
func (s *Session) Listen(addr string) (net.Listener, error) {
	return s.client.Listen("tcp", addr)
}
