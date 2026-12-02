package apiclient

import (
	"encoding/json"
	"fmt"
)

// StatusPageSubscriber is a subscriber of a status page.
type StatusPageSubscriber struct {
	ID      int    `json:"id"`
	Channel string `json:"channel"`
	Status  string `json:"status"`
	// Target is the email address, or only the host of a webhook URL (its path
	// is a secret).
	Target              string  `json:"target"`
	Label               *string `json:"label"`
	ContactEmail        *string `json:"contactEmail"`
	ComponentMonitorIDs []int   `json:"componentMonitorIds"`
	ComponentItemIDs    []int   `json:"componentItemIds"`
	Source              string  `json:"source"`
	// WebhookSecret is only present in the create response of a webhook.
	WebhookSecret *string `json:"webhookSecret"`
}

// StatusPageSubscriberInput adds a subscriber to a status page.
type StatusPageSubscriberInput struct {
	Channel             string  `json:"channel"`
	Target              string  `json:"target"`
	ContactEmail        *string `json:"contactEmail,omitempty"`
	Label               *string `json:"label,omitempty"`
	ComponentMonitorIDs []int   `json:"componentMonitorIds,omitempty"`
	ComponentItemIDs    []int   `json:"componentItemIds,omitempty"`
}

func (c *Client) CreateStatusPageSubscriber(statusPageID int, input StatusPageSubscriberInput) (*StatusPageSubscriber, error) {
	body, err := c.post(fmt.Sprintf("/api/v1/status-page/%d/subscribers", statusPageID), input)
	if err != nil {
		return nil, err
	}
	var result StatusPageSubscriber
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling status page subscriber: %w", err)
	}
	return &result, nil
}

func (c *Client) ListStatusPageSubscribers(statusPageID int) ([]StatusPageSubscriber, error) {
	return AutoPaginate[StatusPageSubscriber](c, fmt.Sprintf("/api/v1/status-page/%d/subscribers", statusPageID))
}

// GetStatusPageSubscriber finds one subscriber of a status page. The API has no
// endpoint for a single subscriber, so the list is searched; a missing
// subscriber is reported as a 404 *APIError.
func (c *Client) GetStatusPageSubscriber(statusPageID, id int) (*StatusPageSubscriber, error) {
	subscribers, err := c.ListStatusPageSubscribers(statusPageID)
	if err != nil {
		return nil, err
	}
	for i := range subscribers {
		if subscribers[i].ID == id {
			return &subscribers[i], nil
		}
	}
	return nil, &APIError{StatusCode: 404, Message: "subscriber not found"}
}

func (c *Client) DeleteStatusPageSubscriber(statusPageID, id int) error {
	return c.delete(fmt.Sprintf("/api/v1/status-page/%d/subscribers/%d", statusPageID, id))
}

// SenderDomainRecord is a DNS record to publish for a custom From domain.
type SenderDomainRecord struct {
	Purpose   string `json:"purpose"`
	Type      string `json:"type"`
	Host      string `json:"host"`
	Value     string `json:"value"`
	Required  bool   `json:"required"`
	Found     bool   `json:"found"`
	Confirmed bool   `json:"confirmed"`
}

// SenderDomain is the domain of a custom From address.
type SenderDomain struct {
	Name    string               `json:"name"`
	Status  string               `json:"status"`
	Records []SenderDomainRecord `json:"records"`
}

// StatusPageSubscriberSender is the sender of the emails a status page sends
// its subscribers.
type StatusPageSubscriberSender struct {
	ReplyTo        *string       `json:"replyTo"`
	FromEmail      *string       `json:"fromEmail"`
	SendingFrom    *string       `json:"sendingFrom"`
	SendingReplyTo *string       `json:"sendingReplyTo"`
	Domain         *SenderDomain `json:"domain"`
}

// StatusPageSubscriberSenderInput replaces both addresses; nil clears one.
type StatusPageSubscriberSenderInput struct {
	ReplyTo   *string `json:"replyTo"`
	FromEmail *string `json:"fromEmail"`
}

func decodeStatusPageSubscriberSender(body []byte) (*StatusPageSubscriberSender, error) {
	var result StatusPageSubscriberSender
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling status page subscriber sender: %w", err)
	}
	return &result, nil
}

func (c *Client) GetStatusPageSubscriberSender(statusPageID int) (*StatusPageSubscriberSender, error) {
	body, err := c.get(fmt.Sprintf("/api/v1/status-page/%d/subscriber-sender", statusPageID))
	if err != nil {
		return nil, err
	}
	return decodeStatusPageSubscriberSender(body)
}

func (c *Client) SetStatusPageSubscriberSender(statusPageID int, input StatusPageSubscriberSenderInput) (*StatusPageSubscriberSender, error) {
	body, err := c.put(fmt.Sprintf("/api/v1/status-page/%d/subscriber-sender", statusPageID), input)
	if err != nil {
		return nil, err
	}
	return decodeStatusPageSubscriberSender(body)
}
