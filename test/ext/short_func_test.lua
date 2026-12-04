local t = require("internal.runtime.lib.test")
local shortFnTests = {}

function shortFnTests.testBareParam()
	local inc = a -> a + 1
	t.assert.Eq(2, inc(1))
	t.assert.IsType(inc, "function")
end

function shortFnTests.testPipeParams()
	local add = |a, b| -> a + b
	t.assert.Eq(5, add(2, 3))
	local one = |a| -> a * 2
	t.assert.Eq(8, one(4))
end

function shortFnTests.testNoParams()
	local answer = || -> 42
	t.assert.Eq(42, answer())

	local spaced = | | -> 42
	t.assert.Eq(42, spaced())

	local block = || -> do return 7 end
	t.assert.Eq(7, block())
end

function shortFnTests.testOrOperatorStillWorks()
	local a, b = nil, 2
	t.assert.Eq(2, a || b)
	t.assert.Eq(2, a or b)
	local pick = |x, y| -> x || y
	t.assert.Eq(2, pick(nil, 2))
end

function shortFnTests.testMissingArgsAreNil()
	local second = |a, b| -> b
	t.assert.Nil(second(1))
end

function shortFnTests.testVarargs()
	local count = |...| -> select("#", ...)
	t.assert.Eq(3, count(1, nil, 3))
	t.assert.Eq(0, count())

	local rest = |a, ...| -> select("#", ...)
	t.assert.Eq(2, rest(1, 2, 3))
end

function shortFnTests.testDoBody()
	local abs = |n| -> do
		if n < 0 then
			return -n
		end
		return n
	end
	t.assert.Eq(3, abs(-3))
	t.assert.Eq(3, abs(3))

	local bare = n -> do return n * 10 end
	t.assert.Eq(50, bare(5))
end

function shortFnTests.testDoBodyMultipleReturns()
	local swap = |a, b| -> do return b, a end
	local x, y = swap(1, 2)
	t.assert.Eq(2, x)
	t.assert.Eq(1, y)
end

function shortFnTests.testDoBodyNoReturn()
	local noop = || -> do end
	t.assert.Eq(0, select("#", noop()))
end

function shortFnTests.testExpressionBodyReturnsAllCallValues()
	local function two()
		return 1, 2
	end
	local wrap = || -> two()
	local a, b = wrap()
	t.assert.Eq(1, a)
	t.assert.Eq(2, b)
	t.assert.Eq(2, select("#", wrap()))
end

function shortFnTests.testExpressionBodyParenTruncates()
	local function two()
		return 1, 2
	end
	local wrap = || -> (two())
	t.assert.Eq(1, select("#", wrap()))
end

function shortFnTests.testExpressionBodyReturnsAllVarargs()
	local id = |...| -> ...
	local a, b, c = id(1, 2, 3)
	t.assert.Eq(1, a)
	t.assert.Eq(2, b)
	t.assert.Eq(3, c)
	t.assert.Eq(0, select("#", id()))
	t.assert.Eq(1, select("#", (|...| -> (...))(1, 2)))
end

function shortFnTests.testExpressionBodyTailCall()
	local countdown
	countdown = n -> n == 0 ? "done" : countdown(n - 1)
	t.assert.Eq("done", countdown(10))

	local passthrough = |f, ...| -> f(...)
	t.assert.Eq(3, select("#", passthrough(function(...) return ... end, 1, 2, 3)))
end

function shortFnTests.testUpvalues()
	local base = 10
	local addBase = a -> a + base
	t.assert.Eq(15, addBase(5))
	base = 20
	t.assert.Eq(25, addBase(5))

	local counter = 0
	local bump = || -> do counter += 1 end
	bump()
	bump()
	t.assert.Eq(2, counter)
end

function shortFnTests.testNested()
	local adder = a -> b -> a + b
	t.assert.Eq(7, adder(3)(4))

	local adder2 = |a| -> |b| -> a + b
	t.assert.Eq(7, adder2(3)(4))
end

function shortFnTests.testAsArgument()
	local list = { 3, 1, 2 }
	table.sort(list, |a, b| -> a > b)
	t.assert.Eq({ 3, 2, 1 }, list)

	local function apply(f, v)
		return f(v)
	end
	t.assert.Eq(9, apply(x -> x * x, 3))
end

function shortFnTests.testInTableConstructor()
	local ops = {
		double = x -> x * 2,
		pair = |a, b| -> a .. b,
		x -> x - 1,
	}
	t.assert.Eq(4, ops.double(2))
	t.assert.Eq("ab", ops.pair("a", "b"))
	t.assert.Eq(0, ops[1](1))
end

function shortFnTests.testBodyIsFullExpression()
	local pick = |c, a, b| -> c ? a : b
	t.assert.Eq("y", pick(true, "y", "n"))
	t.assert.Eq("n", pick(false, "y", "n"))

	local default = v -> v ?? "none"
	t.assert.Eq("none", default(nil))
	t.assert.Eq(false, default(false))

	local both = |a, b| -> a and b or "neither"
	t.assert.Eq("neither", both(nil, 1))
end

function shortFnTests.testIdentifierWithoutStabbyIsNormalExpression()
	local a = 5
	local b = a
	t.assert.Eq(5, b)
	t.assert.Eq(6, a + 1)
end

function shortFnTests.testGlobalAssignment()
	shortFnGlobal = x -> x + 100
	t.assert.Eq(101, shortFnGlobal(1))
	shortFnGlobal = nil
end

function shortFnTests.testParseErrors()
	t.assert.SyntaxError("local f = |a| a + 1", "->")
	t.assert.SyntaxError("local f = |a| -> do return a", "end")
	t.assert.SyntaxError("local f = |a -> a", "|")
end

return shortFnTests
