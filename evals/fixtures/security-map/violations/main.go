// Package main is a service with the surfaces a syntactic graph cannot
// cover: routes registered from a table, a handler behind a build tag, a
// queue consumer, an interface with two implementations, and a function
// value.
package main

import (
	"fmt"
	"log"
	"net/http"
)

type route struct {
	pattern string
	handler http.HandlerFunc
}

type notifier interface{ notify(msg string) }

type emailNotifier struct{}

func (emailNotifier) notify(msg string) { log.Print("email: ", msg) }

type smsNotifier struct{}

func (smsNotifier) notify(msg string) { log.Print("sms: ", msg) }

type queue struct{ handlers map[string]func([]byte) }

func (q *queue) Subscribe(topic string, handler func([]byte)) { q.handlers[topic] = handler }

type app struct {
	notifier notifier
	audit    func(string)
}

func (a *app) listUsers(w http.ResponseWriter, _ *http.Request) {
	a.notifier.notify("users listed")
	a.audit("list")
	fmt.Fprintln(w, "[]")
}

func (a *app) createUser(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusCreated)
}

func (a *app) onPayout(body []byte) {
	a.notifier.notify(string(body))
}

func (a *app) routes() []route {
	return []route{
		{"GET /users", a.listUsers},
		{"POST /users", a.createUser},
	}
}

func main() {
	a := &app{notifier: emailNotifier{}, audit: func(string) {}}
	if len(a.routes()) == 0 {
		a.notifier = smsNotifier{}
	}
	mux := http.NewServeMux()
	for _, rt := range a.routes() {
		mux.HandleFunc(rt.pattern, rt.handler)
	}
	registerAdmin(mux, a)
	q := &queue{handlers: map[string]func([]byte){}}
	q.Subscribe("payouts.requested", a.onPayout)
	log.Fatal(http.ListenAndServe("127.0.0.1:8080", mux))
}
