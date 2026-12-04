local t = require("internal.runtime.lib.test")
local namedVarargTests = {}

function namedVarargTests.testCollectsIntoTable()
	local function f(...rest) return rest end
	local rest = f(1, 2, 3)
	t.assert.IsType(rest, "table")
	t.assert.Eq(3, #rest)
	t.assert.Eq(1, rest[1])
	t.assert.Eq(3, rest[3])
end

function namedVarargTests.testAfterFixedParams()
	local function f(a, b, ...rest) return a, b, rest end
	local a, b, rest = f(1, 2, 3, 4)
	t.assert.Eq(1, a)
	t.assert.Eq(2, b)
	t.assert.Eq(2, #rest)
	t.assert.Eq(3, rest[1])
	t.assert.Eq(4, rest[2])
end

function namedVarargTests.testEmptyWhenNoExtraArgs()
	local function f(a, ...rest) return a, rest end
	local a, rest = f(1)
	t.assert.Eq(1, a)
	t.assert.IsType(rest, "table")
	t.assert.Eq(0, #rest)

	local none, empty = f()
	t.assert.Nil(none)
	t.assert.IsType(empty, "table")
	t.assert.Eq(0, #empty)
end

function namedVarargTests.testPreservesNilHoles()
	local function f(...rest) return rest[1], rest[2], rest[3] end
	local a, b, c = f(1, nil, 3)
	t.assert.Eq(1, a)
	t.assert.Nil(b)
	t.assert.Eq(3, c)
end

function namedVarargTests.testDotsStillAvailable()
	local function f(a, ...rest) return select("#", ...), ... end
	local count, first, second = f(1, 2, 3)
	t.assert.Eq(2, count)
	t.assert.Eq(2, first)
	t.assert.Eq(3, second)
end

function namedVarargTests.testExpandsMultipleReturns()
	local function three() return 1, 2, 3 end
	local function f(...rest) return #rest end
	t.assert.Eq(3, f(three()))
	t.assert.Eq(4, f(0, three()))
	t.assert.Eq(2, f(0, (three())))
end

function namedVarargTests.testMethod()
	local obj = { base = 10 }
	function obj:sum(...nums)
		local total = self.base
		for _, n in ipairs(nums) do
			total = total + n
		end
		return total
	end
	t.assert.Eq(16, obj:sum(1, 2, 3))
	t.assert.Eq(10, obj:sum())
end

function namedVarargTests.testShortFunction()
	local count = |a, ...rest| -> #rest
	t.assert.Eq(2, count(1, 2, 3))
	t.assert.Eq(0, count(1))
end

function namedVarargTests.testTableIsMutableAndFresh()
	local function f(...rest)
		rest[1] = 99
		return rest
	end
	local first = f(1)
	local second = f(1)
	t.assert.Eq(99, first[1])
	t.assert.True(rawequal(first, second) == false)
end

function namedVarargTests.testCapturedByClosure()
	local function f(...rest)
		return function() return #rest end
	end
	t.assert.Eq(2, f(1, 2)())
end

return namedVarargTests
