package service

import (
	"fmt"
	"log"
	"runtime/debug"
)

// logNotify registra falha de e-mail sem interromper a operação principal:
// remover um anúncio não pode falhar porque o SMTP caiu.
func logNotify(err error, what string) {
	if err != nil {
		log.Printf("falha ao enviar e-mail (%s): %v", what, err)
	}
}

// goNotify roda o envio numa goroutine e registra a falha. Um panic ali vira log: o
// Recovery do gin não cobre goroutines, e sem o recover um bug no envio derrubaria a API.
func goNotify(what string, send func() error) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logNotify(fmt.Errorf("panic: %v\n%s", r, debug.Stack()), what)
			}
		}()
		logNotify(send(), what)
	}()
}
