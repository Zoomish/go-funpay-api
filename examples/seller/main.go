package main

import (
	"context"
	"log"
	"os"

	"github.com/Zoomish/go-funpay-api"
)

func main() {
	key := os.Getenv("FUNPAY_GOLDEN_KEY")
	if key == "" {
		log.Fatal("FUNPAY_GOLDEN_KEY is empty")
	}
	c, err := funpay.New(funpay.Options{
		GoldenKey: key,
		UserAgent: "MyService/1.0",
	})
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	if err = c.Refresh(ctx); err != nil {
		log.Fatal(err)
	}
	runner := funpay.NewRunner(c)
	if _, err = runner.Poll(ctx); err != nil {
		log.Fatal(err)
	}
	events, err := runner.Poll(ctx)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("events: %d", len(events))
	for _, event := range events {
		switch event.Kind {
		case funpay.EventNewMessage:
			if event.Message == nil {
				continue
			}
			if _, err = c.SendMessage(ctx, event.Message.ChatID, "принял", runner); err != nil {
				log.Fatal(err)
			}
		case funpay.EventNewOrder:
			if event.Order == nil {
				continue
			}
			log.Printf("order %s", event.Order.ID)
		}
	}
}
