// Package calc calculates the value of an integer expression such as
// "2 * (3 + 4) - 1".
//
// An expression consists of
//
//   - numbers: one or more decimal digits,
//   - the binary operators + - * / %,
//   - the sign -, which may be repeated ("--3" is 3),
//   - parentheses,
//   - spaces and tabs, which may be anywhere except inside a number.
//
// The sign binds tighter than * / %, and these bind tighter than + and -.
// Operators of the same level are calculated from left to right. All values
// are int64. As in Go, division cuts towards zero, and the result of % has the
// sign of the left operand.
package calc

import (
	"errors"
	"math"
)

// MaxDepth is how deep parentheses may be nested: "((1))" has depth 2.
const MaxDepth = 50

// maxStack is enough for every expression: at each level at most two values
// wait for their right operand, as in 1 + 2 * ( ... ).
const maxStack = 2*MaxDepth + 3

// The errors that Eval returns.
var (
	ErrSyntax   = errors.New("calc: syntax error")
	ErrDepth    = errors.New("calc: parentheses nested too deep")
	ErrOverflow = errors.New("calc: overflow")
	ErrDivide   = errors.New("calc: division by zero")
)

// Eval returns the value of the expression. It never panics.
//
// The whole text is read before anything is calculated. If the text is not an
// expression, the error is ErrSyntax. If it opens more than MaxDepth
// parentheses inside each other, the error is ErrDepth. If both are true, the
// problem further to the left is reported.
//
// The calculation returns ErrOverflow if a number, a result or any
// intermediate result does not fit in an int64, and ErrDivide for / or % with
// 0 on the right. The left operand is calculated before the right one, and the
// first problem is returned. A number is read without its sign, so
// "-9223372036854775808" is ErrOverflow. The value of x % -1 is always 0.
//
// If the error is not nil, the value is 0.
func Eval(expr string) (int64, error) {
	steps, err := parse(expr)
	if err != nil {
		return 0, err
	}
	return run(steps)
}

// step is one step of the calculation, in postfix order. The operator 'n'
// changes the sign, and 0 stands for a number.
type step struct {
	op       byte
	value    int64
	tooLarge bool
}

// parse turns the text into postfix order with the shunting-yard algorithm.
func parse(expr string) ([]step, error) {
	var steps []step
	var waiting []byte // operators and open parentheses
	depth := 0
	wantValue := true
	i := 0
	for i < len(expr) {
		c := expr[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case wantValue && c >= '0' && c <= '9':
			var s step
			s, i = number(expr, i)
			steps = append(steps, s)
			wantValue = false
		case wantValue && c == '-':
			waiting = append(waiting, 'n')
			i++
		case wantValue && c == '(':
			depth++
			if depth > MaxDepth {
				return nil, ErrDepth
			}
			waiting = append(waiting, '(')
			i++
		case !wantValue && c == ')':
			for len(waiting) > 0 && waiting[len(waiting)-1] != '(' {
				steps = append(steps, step{op: waiting[len(waiting)-1]})
				waiting = waiting[:len(waiting)-1]
			}
			if len(waiting) == 0 {
				return nil, ErrSyntax
			}
			waiting = waiting[:len(waiting)-1]
			depth--
			i++
		case !wantValue && c != 'n' && level(c) > 0:
			for len(waiting) > 0 && level(waiting[len(waiting)-1]) >= level(c) {
				steps = append(steps, step{op: waiting[len(waiting)-1]})
				waiting = waiting[:len(waiting)-1]
			}
			waiting = append(waiting, c)
			wantValue = true
			i++
		default:
			return nil, ErrSyntax
		}
	}
	if wantValue || depth > 0 {
		return nil, ErrSyntax
	}
	for len(waiting) > 0 {
		steps = append(steps, step{op: waiting[len(waiting)-1]})
		waiting = waiting[:len(waiting)-1]
	}
	return steps, nil
}

// number reads the digits that start at i and returns the position after them.
func number(expr string, i int) (step, int) {
	var s step
	for ; i < len(expr) && expr[i] >= '0' && expr[i] <= '9'; i++ {
		digit := int64(expr[i] - '0')
		if s.value > (math.MaxInt64-digit)/10 {
			s.tooLarge = true
		}
		s.value = s.value*10 + digit
	}
	return s, i
}

func level(op byte) int {
	switch op {
	case '+', '-':
		return 1
	case '*', '/', '%':
		return 2
	case 'n':
		return 3
	}
	return 0
}

func run(steps []step) (int64, error) {
	var stack [maxStack]int64
	n := 0
	for _, s := range steps {
		switch s.op {
		case 0:
			if s.tooLarge {
				return 0, ErrOverflow
			}
			stack[n] = s.value
			n++
		case 'n':
			if stack[n-1] == math.MinInt64 {
				return 0, ErrOverflow
			}
			stack[n-1] = -stack[n-1]
		default:
			v, err := apply(s.op, stack[n-2], stack[n-1])
			if err != nil {
				return 0, err
			}
			n--
			stack[n-1] = v
		}
	}
	return stack[0], nil
}

func apply(op byte, a, b int64) (int64, error) {
	switch op {
	case '+':
		if c := a + b; (c > a) == (b > 0) {
			return c, nil
		}
		return 0, ErrOverflow
	case '-':
		if c := a - b; (c < a) == (b > 0) {
			return c, nil
		}
		return 0, ErrOverflow
	case '*':
		return multiply(a, b)
	}
	if b == 0 {
		return 0, ErrDivide
	}
	if op == '%' {
		return a % b, nil
	}
	if a == math.MinInt64 && b == -1 {
		return 0, ErrOverflow
	}
	return a / b, nil
}

func multiply(a, b int64) (int64, error) {
	// The product of two small numbers always fits.
	const small = 1 << 31
	if a > -small && a < small && b > -small && b < small {
		return a * b, nil
	}
	if a == 0 || b == 0 {
		return 0, nil
	}
	c := a * b
	if (a == -1 && b == math.MinInt64) || (b == -1 && a == math.MinInt64) || c/b != a {
		return 0, ErrOverflow
	}
	return c, nil
}
