package app

import (
	"bufio"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
)

// change avisa o front sobre o que mudou; ele busca os dados de novo pela API.
type change struct {
	Topic  string `json:"topic"` // items | messages | requests | projects | runners | assistant | variables | live
	ItemID int64  `json:"itemId,omitempty"`
	Alert  *alert `json:"alert,omitempty"`
	Live   *live  `json:"live,omitempty"` // sem ItemID, é o assistente
	onlyTo int64  // usuário que pode receber; 0 é todos
}

// live é o texto que o agente está escrevendo agora. Não é gravado.
type live struct {
	Kind string `json:"kind"` // text | thinking | tool | "" quando termina
	Text string `json:"text"`
}

type alert struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
}

type bus struct {
	mu   sync.Mutex
	subs map[chan change]struct{}
}

func newBus() *bus { return &bus{subs: map[chan change]struct{}{}} }

func (b *bus) publish(c change) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for s := range b.subs {
		select {
		case s <- c:
		default: // assinante travado: derruba, e o navegador reconecta e recarrega
			delete(b.subs, s)
			close(s)
		}
	}
}

func (b *bus) subscribe() chan change {
	ch := make(chan change, 256)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *bus) unsubscribe(ch chan change) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.subs[ch]; ok {
		delete(b.subs, ch)
		close(ch)
	}
}

func (a *App) stream(c fiber.Ctx) error {
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("X-Accel-Buffering", "no")
	token := hashToken(c.Cookies(cookieName))
	me := user(c).ID
	ch := a.bus.subscribe()
	return c.SendStreamWriter(func(w *bufio.Writer) {
		defer a.bus.unsubscribe(ch)
		tick := time.NewTicker(20 * time.Second)
		defer tick.Stop()
		fmt.Fprint(w, "event: ready\ndata: {}\n\n")
		if w.Flush() != nil {
			return
		}
		for {
			select {
			case ev, ok := <-ch:
				if !ok {
					return
				}
				if ev.onlyTo != 0 && ev.onlyTo != me { // a conversa com o assistente é particular
					continue
				}
				b, _ := json.Marshal(ev)
				fmt.Fprintf(w, "data: %s\n\n", b)
			case <-tick.C:
				if _, err := a.q.GetSessionUser(bg, token); err != nil {
					return // sessão encerrada ou usuário desativado
				}
				fmt.Fprint(w, ": ping\n\n")
			}
			if w.Flush() != nil {
				return
			}
		}
	})
}
