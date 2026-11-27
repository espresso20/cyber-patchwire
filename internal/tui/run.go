package tui

import tea "charm.land/bubbletea/v2"

// Long operations run in a goroutine and talk to the app through a channel.
// Each message is one of: a line of output, a question that waits for an
// answer, or the final result. Update reads the next one with waitRun.

type lineMsg struct{ text string }

type promptMsg struct {
	text    string
	confirm bool
	reply   chan string
}

type doneMsg struct {
	res any
	err error
}

// chanSession is the Session a goroutine uses. It blocks until the app has
// answered each question.
type chanSession struct{ out chan<- tea.Msg }

func (c chanSession) Say(line string) { c.out <- lineMsg{text: line} }

func (c chanSession) Confirm(prompt string) bool {
	reply := make(chan string, 1)
	c.out <- promptMsg{text: prompt, confirm: true, reply: reply}
	return <-reply == "y"
}

func (c chanSession) Input(prompt string) (string, error) {
	reply := make(chan string, 1)
	c.out <- promptMsg{text: prompt, reply: reply}
	return <-reply, nil
}

// resetSession answers the first confirmation itself, because the red panel
// on the reset screen was the confirmation. Later questions go to the user.
type resetSession struct {
	Session
	answeredFirst bool
}

func (r *resetSession) Confirm(prompt string) bool {
	if !r.answeredFirst {
		r.answeredFirst = true
		return true
	}
	return r.Session.Confirm(prompt)
}

// collector is a Session for operations that only print, such as logs.
type collector struct{ lines []string }

func (c *collector) Say(line string) { c.lines = append(c.lines, line) }

func (c *collector) Confirm(string) bool { return false }

func (c *collector) Input(string) (string, error) { return "", errNoInput }

type inputError string

func (e inputError) Error() string { return string(e) }

const errNoInput = inputError("no input in this view")
