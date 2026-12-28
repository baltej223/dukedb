package transport

import (
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/baltej223/dukedb/internal/cluster"
	"github.com/baltej223/dukedb/scripts"
)

type MessageType int

const (
	PING MessageType = iota
	PONG

	PUT
	PUT_ACK
	PUT_REJ
	PUT_REDIRECT

	GET
	GET_RESPONSE
	GET_REJ
	GET_REDIRECT

	JOIN
	JOIN_ACK
	JOIN_REJECT

	GOSSIPMEMBERSHIP
	SYNC_MEMBERSHIP
	SYNC_MEMBERSHIP_RESPONSE
)

func (m MessageType) String() string {
	switch m {
	case PING:
		return "PING"
	case PONG:
		return "PONG"
	case PUT:
		return "PUT"
	case PUT_ACK:
		return "PUT_ACK"
	case PUT_REJ:
		return "PUT_REJ"
	case PUT_REDIRECT:
		return "PUT_REDIRECT"
	case GET:
		return "GET"
	case GET_RESPONSE:
		return "GET_RESPONSE"
	case GET_REJ:
		return "GET_REJECT"
	case GET_REDIRECT:
		return "GET_REDIRECT"
	case JOIN:
		return "JOIN"
	case JOIN_ACK:
		return "JOIN_ACK"
	case JOIN_REJECT:
		return "JOIN_REJECT"
	case GOSSIPMEMBERSHIP:
		return "GOSSIP_MEMBERSHIP"
	case SYNC_MEMBERSHIP:
		return "SYNC_MEMBERSHIP"
	case SYNC_MEMBERSHIP_RESPONSE:
		return "SYNC_MEMBERSHIP_RESPONSE"
	default:
		return "UNKNOWN"
	}
}

func ParseMessageType(s string) (MessageType, error) {
	switch strings.TrimSpace(s) {
	case "PING":
		return PING, nil
	case "PONG":
		return PONG, nil
	case "PUT":
		return PUT, nil
	case "PUT_ACK":
		return PUT_ACK, nil
	case "PUT_REJ":
		return PUT_REJ, nil
	case "PUT_REDIRECT":
		return PUT_REDIRECT, nil
	case "GET":
		return GET, nil
	case "GET_RESPONSE":
		return GET_RESPONSE, nil
	case "GET_REJECT":
		return GET_REJ, nil
	case "GET_REDIRECT":
		return GET_REDIRECT, nil
	case "JOIN":
		return JOIN, nil
	case "JOIN_ACK":
		return JOIN_ACK, nil
	case "JOIN_REJECT":
		return JOIN_REJECT, nil
	case "GOSSIP_MEMBERSHIP":
		return GOSSIPMEMBERSHIP, nil
	case "SYNC_MEMBERSHIP":
		return SYNC_MEMBERSHIP, nil
	case "SYNC_MEMBERSHIP_RESPONSE":
		return SYNC_MEMBERSHIP_RESPONSE, nil
	default:
		return 0, fmt.Errorf("unknown message type: %s", s)
	}
}

type Peer = cluster.Peer

type Message struct {
	Type      MessageType
	RequestID string
	Headers   map[string]string
}

type ParsedMessage struct {
	Type      MessageType
	RequestID string

	MembershipVersion int
	NodeID            string
	Addr              string

	Key   string
	Value []byte

	Found   bool //
	Success bool // What is the difference?

	Reason string

	Peers              []Peer
	SuspectedDeadPeers []SuspectedPeer

	SuggestedOwner string
	SuggestedAddr  string
}

type SuspectedPeer struct {
	Peer      cluster.Peer
	SinceUnix int64
}

func (PM ParsedMessage) String() string {
	result := "TYPE " + PM.Type.String() + "\n"
	result += "REQUEST_ID " + PM.RequestID + "\n"

	return result
}

func EncodeValue(v []byte) string {
	return base64.StdEncoding.EncodeToString(v)
}

func DecodeValue(v string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(v)
}

// Serialize converts the Message struct to string
func Serialize(msg Message) string {
	var b strings.Builder

	b.WriteString(msg.Type.String())
	b.WriteByte('\n')

	b.WriteString("REQUEST_ID ")
	b.WriteString(msg.RequestID)
	b.WriteByte('\n')

	keys := make([]string, 0, len(msg.Headers))

	for k := range msg.Headers {
		if k == "REQUEST_ID" {
			continue
		}
		keys = append(keys, k)
	}

	sort.Strings(keys)

	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte(' ')
		b.WriteString(msg.Headers[k])
		b.WriteByte('\n')
	}

	return b.String()
}

func Parse(raw string) (ParsedMessage, error) {
	// type TheRequestsHavingPeers = GOSSIPMEMBERSHIP or JOIN_ACK

	raw = strings.TrimLeft(raw, " \t\r\n")

	if raw == "" {
		return ParsedMessage{}, errors.New("empty message")
	}

	lines := strings.Split(raw, "\n")

	msgType, err := ParseMessageType(lines[0])
	if err != nil {
		return ParsedMessage{}, err
	}

	headers := make(map[string]string)

	for _, line := range lines[1:] {
		// Preserve the separator for an empty base64 value, including the final header.
		if strings.HasPrefix(line, "VALUE_BASE64 ") && strings.TrimSpace(line) == "VALUE_BASE64" {
			headers["VALUE_BASE64"] = ""
			continue
		}
		line = strings.TrimSpace(line)

		if line == "" {
			continue
		}

		parts := strings.SplitN(line, " ", 2)

		if len(parts) != 2 {
			return ParsedMessage{}, fmt.Errorf("invalid line: %s", line)
		}

		headers[parts[0]] = parts[1]
	}

	msg := ParsedMessage{
		Type:      msgType,
		RequestID: headers["REQUEST_ID"],
	}

	switch msgType {

	case PING:
		msg.NodeID = headers["NODE_ID"]

	case PONG:
		msg.NodeID = headers["NODE_ID"]

	case JOIN:
		msg.NodeID = headers["NODE_ID"]
		msg.Addr = headers["ADDR"]

	case PUT:
		msg.NodeID = headers["NODE_ID"]
		msg.Key = headers["KEY"]

		version, err := strconv.Atoi(headers["MEMBERSHIP_VERSION"])
		if err != nil {
			return ParsedMessage{}, err
		}
		msg.MembershipVersion = version

		if encoded := headers["VALUE_BASE64"]; encoded != "" {
			msg.Value, err = DecodeValue(encoded)
			if err != nil {
				return ParsedMessage{}, err
			}
		}

	case GET:
		version, err := strconv.Atoi(headers["MEMBERSHIP_VERSION"])
		if err != nil {
			return ParsedMessage{}, err
		}
		msg.MembershipVersion = version
		msg.Key = headers["KEY"]
		msg.NodeID = headers["NODE_ID"]

	case GET_RESPONSE:
		msg.Found = headers["FOUND"] == "true"

		if encoded := headers["VALUE_BASE64"]; encoded != "" {
			msg.Value, err = DecodeValue(encoded)
			if err != nil {
				return ParsedMessage{}, err
			}
		}

	case GET_REJ:
		version, err := strconv.Atoi(headers["MEMBERSHIP_VERSION"])
		if err != nil {
			return ParsedMessage{}, err
		}
		msg.MembershipVersion = version
		msg.Success = headers["SUCCESS"] == "true"

	case GET_REDIRECT:
		version, err := strconv.Atoi(headers["MEMBERSHIP_VERSION"])
		if err != nil {
			return ParsedMessage{}, err
		}
		msg.MembershipVersion = version
		msg.SuggestedOwner = headers["SUGGESTED_OWNER"]
		msg.SuggestedAddr = headers["SUGGESTED_ADDR"]
		msg.Success = headers["SUCCESS"] == "true"

	case PUT_ACK:
		msg.Success = headers["SUCCESS"] == "true"

	case PUT_REJ:
		version, err := strconv.Atoi(headers["MEMBERSHIP_VERSION"])
		if err != nil {
			return ParsedMessage{}, err
		}
		msg.MembershipVersion = version
		msg.Success = headers["SUCCESS"] == "true"

	case PUT_REDIRECT:
		version, err := strconv.Atoi(headers["MEMBERSHIP_VERSION"])
		if err != nil {
			return ParsedMessage{}, err
		}
		msg.MembershipVersion = version

		msg.SuggestedOwner = headers["SUGGESTED_OWNER"]
		msg.SuggestedAddr = headers["SUGGESTED_ADDR"]

		msg.Success = headers["SUCCESS"] == "true"

	case JOIN_REJECT:
		msg.Reason = headers["REASON"]

	case JOIN_ACK:
		version, err := strconv.Atoi(headers["MEMBERSHIP_VERSION"])
		if err != nil {
			return ParsedMessage{}, err
		}
		msg.MembershipVersion = version
		msg.Peers, _ = parsePeers(headers)

	case GOSSIPMEMBERSHIP:
		version, err := strconv.Atoi(headers["MEMBERSHIP_VERSION"])
		if err != nil {
			return ParsedMessage{}, err
		}
		msg.MembershipVersion = version
		msg.Peers, _ = parsePeers(headers) // Both of these messages looks exactly the same
		msg.SuspectedDeadPeers, err = parseSuspectedPeers(headers)
		if err != nil {
			return ParsedMessage{}, err
		}

	case SYNC_MEMBERSHIP:
		msg.NodeID = headers["NODE_ID"]

	case SYNC_MEMBERSHIP_RESPONSE:
		version, err := strconv.Atoi(headers["MEMBERSHIP_VERSION"])
		if err != nil {
			return ParsedMessage{}, err
		}
		msg.MembershipVersion = version
		msg.Peers, _ = parsePeers(headers)
		// It again looks exactly same as GOSSIPMEMBERSHIP and JOIN ACK

	}

	return msg, nil
}

func createRequestID() (string, error) {
	id, err := scripts.RandomString(20)
	if err != nil {
		return "", err
	}

	if len(id) != 20 {
		return "", fmt.Errorf(
			"invalid request id length: got=%d want=20",
			len(id),
		)
	}

	return id, nil
}

func parsePeers(headers map[string]string) ([]cluster.Peer, error) {
	countStr := headers["PEER_COUNT"]

	count, err := strconv.Atoi(countStr)
	if err != nil {
		return []cluster.Peer{}, err
	}

	peers := make([]Peer, 0, count)

	for i := 0; i < count; i++ {

		nodeID := headers[fmt.Sprintf(
			"PEER_%d_NODE_ID",
			i,
		)]

		addr := headers[fmt.Sprintf(
			"PEER_%d_ADDR",
			i,
		)]

		peers = append(
			peers,
			Peer{
				NodeID: nodeID,
				Addr:   addr,
			},
		)
	}

	return peers, nil
}

func parseSuspectedPeers(headers map[string]string) ([]SuspectedPeer, error) {
	countStr := headers["SUSPECTED_PEER_COUNT"]

	count, err := strconv.Atoi(countStr)
	if err != nil {
		return nil, err
	}

	peers := make([]SuspectedPeer, 0, count)

	for i := 0; i < count; i++ {

		nodeID := headers[fmt.Sprintf(
			"SUSPECTED_PEER_%d_NODE_ID",
			i,
		)]

		addr := headers[fmt.Sprintf(
			"SUSPECTED_PEER_%d_ADDR",
			i,
		)]

		// NOTE: CHECK LINE 410
		// sinceStr := headers[fmt.Sprintf(
		// 	"SUSPECTED_PEER_%d_SINCE",
		// 	i,
		// )]
		//
		// sinceUnix, err := strconv.ParseInt(
		// 	sinceStr,
		// 	10,
		// 	64,
		// )
		// if err != nil {
		// 	return nil, err
		// }
		//
		peers = append(
			peers,
			SuspectedPeer{
				Peer: Peer{
					NodeID: nodeID,
					Addr:   addr,
				},
				// SinceUnix: sinceUnix,
			},
		)
	}

	return peers, nil
}

// ----------------------------------------------------
// REQUEST BUILDERS
// ----------------------------------------------------

func CreatePingMessage(
	nodeID string,
) (Message, error) {
	requestID, err := createRequestID()
	if err != nil {
		return Message{}, err
	}

	return Message{
		Type:      PING,
		RequestID: requestID,
		Headers: map[string]string{
			"NODE_ID": nodeID,
		},
	}, nil
}

func CreatePutMessage(
	key string,
	value []byte,
	menodeID string,
	membershipVersion int,
) (Message, error) {
	requestID, err := createRequestID()
	if err != nil {
		return Message{}, err
	}

	return Message{
		Type:      PUT,
		RequestID: requestID,
		Headers: map[string]string{
			"MEMBERSHIP_VERSION": strconv.Itoa(membershipVersion),
			"NODE_ID":            menodeID,
			"KEY":                key,
			"VALUE_BASE64":       EncodeValue(value),
		},
	}, nil
}

func CreateGetMessage(
	key string,
	nodeID string,
	membershipVersion int,
) (Message, error) {
	requestID, err := createRequestID()
	if err != nil {
		return Message{}, err
	}

	return Message{
		Type:      GET,
		RequestID: requestID,
		Headers: map[string]string{
			"MEMBERSHIP_VERSION": strconv.Itoa(membershipVersion),
			"NODE_ID":            nodeID,
			"KEY":                key,
		},
	}, nil
}

func CreateJoinMessage(
	nodeID string,
	addr string,
) (Message, error) {
	requestID, err := createRequestID()
	if err != nil {
		return Message{}, err
	}

	return Message{
		Type:      JOIN,
		RequestID: requestID,
		Headers: map[string]string{
			"NODE_ID": nodeID,
			"ADDR":    addr,
		},
	}, nil
}

func CreateMembershipMessage(
	peers []Peer,
	suspectedDeadPeers []cluster.Peer,
	membershipVersion int,
) (Message, error) {
	requestID, err := createRequestID()
	if err != nil {
		return Message{}, err
	}

	headers := map[string]string{
		"MEMBERSHIP_VERSION": strconv.Itoa(membershipVersion),
		"PEER_COUNT":         strconv.Itoa(len(peers)),
	}

	for i, peer := range peers {

		headers[fmt.Sprintf(
			"PEER_%d_NODE_ID",
			i,
		)] = peer.NodeID

		headers[fmt.Sprintf(
			"PEER_%d_ADDR",
			i,
		)] = peer.Addr
	}

	headers["SUSPECTED_PEER_COUNT"] = strconv.Itoa(len(suspectedDeadPeers))

	for i, peer := range suspectedDeadPeers {

		headers[fmt.Sprintf(
			"SUSPECTED_PEER_%d_NODE_ID",
			i,
		)] = peer.NodeID

		headers[fmt.Sprintf(
			"SUSPECTED_PEER_%d_ADDR",
			i,
		)] = peer.Addr

		// INFO: CHECK LINE 420

		// NOTE: FIX IT
		// headers[fmt.Sprintf(
		// 	"SUSPECTED_PEER_%d_SINCE",
		// 	i,
		// )] = strconv.FormatInt(
		// 	peer.SinceUnix,
		// 	10,
		// )
	}

	return Message{
		Type:      GOSSIPMEMBERSHIP,
		RequestID: requestID,
		Headers:   headers,
	}, nil
}

func CreateSYNCMembershipMessage(
	nodeID string,
) (Message, error) {
	requestID, err := createRequestID()
	if err != nil {
		return Message{}, err
	}

	return Message{
		Type:      SYNC_MEMBERSHIP,
		RequestID: requestID,
		Headers: map[string]string{
			"NODE_ID": nodeID,
		},
	}, nil
}

// ----------------------------------------------------
// RESPONSE BUILDERS
// ----------------------------------------------------

func CreatePongMessage(
	requestID string,
	nodeID string,
) Message {
	if len(nodeID) == 0 {
		panic("nodeID can't be empty for reply mesages.")
	}
	return Message{
		Type:      PONG,
		RequestID: requestID,
		Headers: map[string]string{
			"NODE_ID": nodeID,
		},
	}
}

func CreatePutACKMessage(
	requestID string,
) Message {
	return Message{
		Type:      PUT_ACK,
		RequestID: requestID,
		Headers: map[string]string{
			"SUCCESS": "true",
		},
	}
}

func CreatePutRedirectMessage(
	requestID string,
	suggestedOwner cluster.Peer,
	membershipVersion int, // current (my) membership version
) Message {
	return Message{
		Type:      PUT_REDIRECT,
		RequestID: requestID,
		Headers: map[string]string{
			"SUCCESS":            "false",
			"MEMBERSHIP_VERSION": strconv.Itoa(membershipVersion),
			"SUGGESTED_OWNER":    suggestedOwner.NodeID,
			"SUGGESTED_ADDR":     suggestedOwner.Addr,
		},
	}
}

func CreatePutREJMessage(
	requestID string,
	membershipVersion int, // current (my) membership version
) Message {
	return Message{
		Type:      PUT_REJ,
		RequestID: requestID,
		Headers: map[string]string{
			"SUCCESS":            "false",
			"MEMBERSHIP_VERSION": strconv.Itoa(membershipVersion),
		},
	}
}

func CreateGetResponseMessage(
	requestID string,
	found bool,
	value []byte,
) Message {
	return Message{
		Type:      GET_RESPONSE,
		RequestID: requestID,
		Headers: map[string]string{
			"FOUND":        strconv.FormatBool(found),
			"VALUE_BASE64": EncodeValue(value),
		},
	}
}

func CreateGetREJMessage(
	requestID string,
	membershipVersion int, // current (my) membership version
) Message {
	return Message{
		Type:      GET_REJ,
		RequestID: requestID,
		Headers: map[string]string{
			"SUCCESS":            "false",
			"MEMBERSHIP_VERSION": strconv.Itoa(membershipVersion),
		},
	}
}

func CreateGetRedirectMessage(
	requestID string,
	suggestedOwner cluster.Peer,
	membershipVersion int, // current (my) membership version
) Message {
	return Message{
		Type:      GET_REDIRECT,
		RequestID: requestID,
		Headers: map[string]string{
			"SUCCESS":            "false",
			"MEMBERSHIP_VERSION": strconv.Itoa(membershipVersion),
			"SUGGESTED_OWNER":    suggestedOwner.NodeID,
			"SUGGESTED_ADDR":     suggestedOwner.Addr,
		},
	}
}

func CreateJoinACKMessage(
	requestID string,
	peers []Peer,
	membershipVersion int,
) Message {
	headers := map[string]string{
		"PEER_COUNT":         strconv.Itoa(len(peers)),
		"MEMBERSHIP_VERSION": strconv.Itoa(membershipVersion),
	}

	for i, peer := range peers {

		headers[fmt.Sprintf(
			"PEER_%d_NODE_ID",
			i,
		)] = peer.NodeID

		headers[fmt.Sprintf(
			"PEER_%d_ADDR",
			i,
		)] = peer.Addr
	}

	return Message{
		Type:      JOIN_ACK,
		RequestID: requestID,
		Headers:   headers,
	}
}

func CreateJoinREJECTMessage(
	requestID string,
	reason string,
) Message {
	return Message{
		Type:      JOIN_REJECT,
		RequestID: requestID,
		Headers: map[string]string{
			"REASON": reason,
		},
	}
}

func CreateSYNCMebershipResponseMessage(
	// This is literally same as CreateJoinACKMessage() and as CreateMembershipMessage()
	peers []Peer,
	membershipVersion int,
	requestID string,
) (Message, error) {
	headers := map[string]string{
		"MEMBERSHIP_VERSION": strconv.Itoa(membershipVersion),
		"PEER_COUNT":         strconv.Itoa(len(peers)),
	}

	for i, peer := range peers {

		headers[fmt.Sprintf(
			"PEER_%d_NODE_ID",
			i,
		)] = peer.NodeID

		headers[fmt.Sprintf(
			"PEER_%d_ADDR",
			i,
		)] = peer.Addr
	}

	return Message{
		Type:      SYNC_MEMBERSHIP_RESPONSE,
		RequestID: requestID,
		Headers:   headers,
	}, nil
}
