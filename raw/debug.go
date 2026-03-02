package raw

import "fmt"

func (c *Connection) debugLogArgf(format string, a ...any) {
	if !c.debug {
		return
	}

	if c.debugCont {
		fmt.Fprint(&c.debugSb, ", ")
	} else {
		c.debugCont = true
	}
	fmt.Fprintf(&c.debugSb, format, a...)
}

func (c *Connection) debugLogf(format string, a ...any) {
	if !c.debug {
		return
	}

	fmt.Fprintf(&c.debugSb, format, a...)
}

func (c *Connection) debugFlush() {
	if !c.debug {
		return
	}

	c.debugLoggerFn(c.debugSb.String())
	c.debugSb.Reset()
	c.debugCont = false
}
