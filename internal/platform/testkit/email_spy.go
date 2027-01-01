package testkit

import (
	"context"
	"fmt"
	"sync"

	"github.com/etkan/server/internal/shared/contracts/email"
)

// EmailSpy implements email.Sender and captures all sent messages in memory.
type EmailSpy struct {
	mu       sync.Mutex
	messages []email.Message
	failNext error
}

// NewEmailSpy returns an empty EmailSpy.
func NewEmailSpy() *EmailSpy {
	return &EmailSpy{}
}

// Send records the outbound email and returns a synthetic provider ID.
func (s *EmailSpy) Send(_ context.Context, msg email.Message) (email.SendResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failNext != nil {
		err := s.failNext
		s.failNext = nil
		return email.SendResult{}, err
	}
	s.messages = append(s.messages, msg)
	return email.SendResult{ProviderID: fmt.Sprintf("spy-%d", len(s.messages))}, nil
}

// Messages returns a copy of all recorded emails.
func (s *EmailSpy) Messages() []email.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]email.Message, len(s.messages))
	copy(out, s.messages)
	return out
}

// Reset clears recorded messages.
func (s *EmailSpy) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages = nil
	s.failNext = nil
}

// FailNext causes the next Send call to return err.
func (s *EmailSpy) FailNext(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNext = err
}
