local t = require("internal.runtime.lib.test")
local opTests = {}

function opTests.testNilCoalesce()
	t.assert.Eq(false, false ?? true)
	t.assert.Eq("default", nil ?? "default")
	t.assert.Eq("", "" ?? "default")
	t.assert.Eq(0, 0 ?? 42)
end

function opTests.testNilCoalesceRuntime()
	local zero, fzero, f, nothing = 0, 0.0, false, nil
	t.assert.Eq(0, zero ?? 42)
	t.assert.Eq(0.0, fzero ?? 42)
	t.assert.Eq(false, f ?? true)
	t.assert.Eq("d", nothing ?? "d")
	t.assert.Eq(3, nil ?? nothing ?? 3)
	t.assert.Eq(3, 1 + (nothing ?? 2))

	local hit = false
	if nothing ?? true then
		hit = true
	end
	t.assert.Eq(true, hit)
end

function opTests.testNilCoalesceRhsNotEvaluated()
	local called = false
	local function side()
		called = true
		return 1
	end
	local five = 5
	t.assert.Eq(5, five ?? side())
	t.assert.Eq(false, called)
	local nothing = nil
	t.assert.Eq(1, nothing ?? side())
	t.assert.Eq(true, called)
end

function opTests.testNilCoalesceCallLhs()
	local function nilFirst()
		return nil, 2
	end
	local function valFirst()
		return 1, 2
	end
	t.assert.Eq("d", nilFirst() ?? "d")
	t.assert.Eq(1, valFirst() ?? "d")
end

function opTests.testNilCoalesceEqMetamethod()
	local tbl = setmetatable({}, {
		__eq = function()
			return true
		end,
	})
	t.assert.Eq(true, rawequal(tbl, tbl ?? "fallback"))
end

function opTests.testSafeNavigationGet()
	local tbl = {
		foo = {
			bar = 22
		}
	}
	local missing = nil
	local key = "foo"

	t.assert.Eq(22, tbl.foo.bar)
	t.assert.Eq(22, tbl?.foo?.bar)
	t.assert.Eq(22, tbl?.[key]?.["bar"])
	t.assert.Nil(tbl?.name)
	t.assert.Nil(tbl?.foo?.name)
	t.assert.Nil(tbl?.name?.bar)
	t.assert.Nil(missing?.foo)
	t.assert.Nil(missing?.[key])
end

function opTests.testSafeNavigationUpvalue()
	local tbl = {foo = 1}
	local missing = nil
	local function get()
		return tbl?.foo, missing?.foo
	end
	local a, b = get()
	t.assert.Eq(1, a)
	t.assert.Nil(b)
end

function opTests.testSafeNavigationAssign()
	local tbl = {foo = {}}
	local missing = nil

	tbl?.foo?.name = "bobby"
	tbl?.foo?.bar?.name = "bobby"
	tbl?.["foo"]?.age = 3
	missing?.name = "bobby"

	t.assert.Eq("bobby", tbl?.foo?.name)
	t.assert.Eq(3, tbl.foo.age)
	t.assert.Nil(tbl.foo.bar)
	t.assert.Nil(missing)
end

function opTests.testSafeNavigationAssignSkipsRhs()
	local tbl = { foo = {} }
	local missing = nil
	local calls = 0
	local function side()
		calls += 1
		return "v"
	end

	missing?.name = side()
	tbl?.absent?.name = side()
	missing?.[side()] = 1
	t.assert.Eq(0, calls)

	tbl?.foo?.name = side()
	t.assert.Eq("v", tbl.foo.name)
	t.assert.Eq(1, calls)

	local a
	a, missing?.name = side(), side()
	t.assert.Eq("v", a)
	t.assert.Eq(2, calls)
end

function opTests.testSafeNavigationBreaksChainPerLink()
	local missing = nil
	t.assert.Error(function()
		return missing?.b.c
	end, "attempt to index")
end

function opTests.testSafeNavigationMethod()
	local obj = {
		name = "bob",
		greet = function(self, greeting)
			return greeting .. " " .. self.name, "second"
		end,
	}
	local missing = nil
	local evaluated = false
	local function sideEffect()
		evaluated = true
		return "hi"
	end

	t.assert.Eq("hi bob", obj?.:greet("hi"))
	t.assert.Eq("hi bob", obj:greet?.("hi"))
	t.assert.Eq("hi bob", obj?.:greet?.("hi"))
	t.assert.Nil(missing?.:greet(sideEffect()))
	t.assert.Nil(obj:missing?.(sideEffect()))
	t.assert.Eq(false, evaluated)

	local a, b = missing?.:greet("hi")
	t.assert.Nil(a)
	t.assert.Nil(b)
	local c, d = obj?.:greet("hi")
	t.assert.Eq("hi bob", c)
	t.assert.Eq("second", d)
	t.assert.Eq(0, select("#", missing?.:greet("hi")))

	t.assert.Error(function()
		return obj:missing("hi")
	end, "attempt to call")
end

function opTests.testSafeNavigationCall()
	local fn = function(x)
		return x + 1
	end
	local missing = nil
	local function tail(f)
		return f?.(1)
	end

	t.assert.Eq(2, fn?.(1))
	t.assert.Nil(missing?.(1))
	t.assert.Eq(2, tail(fn))
	t.assert.Nil(tail(nil))
end

function opTests.testTernary()
	local yes, no, nothing = "yes", "no", nil
	t.assert.Eq("yes", true ? "yes" : "no")
	t.assert.Eq("no", false ? "yes" : "no")
	t.assert.Eq("yes", 0 ? yes : no)
	t.assert.Eq("no", nothing ? yes : no)
	t.assert.Eq("a", 1 + 1 == 2 ? "a" : "b")
	t.assert.Eq(3, nil ? 1 : false ? 2 : 3)
	t.assert.Eq(2, true ? false ? 1 : 2 : 3)
	t.assert.Eq(11, 1 + (true ? 10 : 20))
end

function opTests.testTernaryOnlyEvaluatesTakenBranch()
	local calls = 0
	local function side()
		calls += 1
		return calls
	end
	t.assert.Eq(1, true ? side() : side())
	t.assert.Eq(2, false ? side() : side())
	t.assert.Eq(2, calls)
end

function opTests.testTernarySuffixedBranches()
	local obj = {
		n = 7,
		get = function(self)
			return self.n
		end,
	}
	t.assert.Eq(7, true ? obj.n : 0)
	t.assert.Eq(7, true ? obj["n"] : 0)
	t.assert.Eq(7, true ? obj.get(obj) : 0)
	t.assert.Eq(7, true ? (obj:get()) : 0)
	t.assert.Eq(7, true ? obj?.:get() : 0)
	t.assert.Eq(7, false ? 0 : obj:get())
	t.assert.Eq(7, (true ? function() return obj:get() end : 0)())
	t.assert.Eq(7, (true ? { obj:get() } : {})[1])
	t.assert.Eq(7, true ? false ? 9 : 7 : 6)
end

function opTests.testTernaryMethodCallInTrueBranchNeedsParens()
	local fn, err = load("local obj = {} return true ? obj:get() : 0")
	t.assert.Nil(fn)
	t.assert.Eq(true, err ~= nil)
end

function opTests.testTernaryMissingColonIsParseError()
	local fn, err = load("return true ? 1 2")
	t.assert.Nil(fn)
	t.assert.Eq(true, err:find("expected") ~= nil)
end

local function multi()
	return "first", nil
end

function opTests.testMultiAssignNonLocal()
	local tbl = {}
	tbl.a, tbl.b = multi()
	t.assert.Eq("first", tbl.a)
	t.assert.Nil(tbl.b)

	globalA, globalB = multi()
	t.assert.Eq("first", globalA)
	t.assert.Nil(globalB)
	globalA, globalB = nil, nil

	local x, y, z = 1, 2, 3
	x, y, z = 9
	t.assert.Eq(9, x)
	t.assert.Nil(y)
	t.assert.Nil(z)
end

function opTests.testCompoundAssignArithmetic()
	local x = 10
	x += 5
	t.assert.Eq(15, x)
	x -= 3
	t.assert.Eq(12, x)
	x *= 2
	t.assert.Eq(24, x)
	x /= 4
	t.assert.Eq(6.0, x)
	x %= 4
	t.assert.Eq(2.0, x)
	x ~= 4
	t.assert.Eq(6, x)

	local s = "10"
	s += 1
	t.assert.Eq(11, s)
end

function opTests.testCompoundAssignBitwise()
	local x = 12
	x &= 10
	t.assert.Eq(8, x)
	x |= 3
	t.assert.Eq(11, x)

	local neg = -16
	neg ~>>= 2
	t.assert.Eq(-4, neg)

	local shift = 1
	shift <<= 4
	t.assert.Eq(16, shift)
	shift >>= 2
	t.assert.Eq(4, shift)

	local logical = -16
	logical >>= 60
	t.assert.Eq(15, logical)
end

function opTests.testCompoundAssignConcat()
	local s = "a"
	s ..= "b"
	t.assert.Eq("ab", s)
	s ..= 1
	t.assert.Eq("ab1", s)

	local tbl = { name = "bob" }
	tbl.name ..= "by"
	t.assert.Eq("bobby", tbl.name)

	local x, y = "x", "y"
	x, y ..= "1", "2"
	t.assert.Eq("x1", x)
	t.assert.Eq("y2", y)

	t.assert.Error(function()
		local n = nil
		n ..= "a"
	end, "attempt to concatenate")
end

function opTests.testCompoundAssignRhsIsGrouped()
	local x = 2
	x *= 1 + 2
	t.assert.Eq(6, x)
	local y = 10
	y -= 2 - 1
	t.assert.Eq(9, y)
end

function opTests.testCompoundAssignTargets()
	local tbl = { n = 1, nested = { n = 1 } }
	tbl.n += 1
	tbl["n"] *= 3
	tbl.nested.n -= 1
	t.assert.Eq(6, tbl.n)
	t.assert.Eq(0, tbl.nested.n)

	compoundGlobal = 1
	compoundGlobal += 1
	t.assert.Eq(2, compoundGlobal)
	compoundGlobal = nil

	local up = 1
	local function bump()
		up += 1
	end
	bump()
	bump()
	t.assert.Eq(3, up)
end

function opTests.testCompoundAssignTargetEvaluatedOnce()
	local keyCalls, tblCalls = 0, 0
	local tbl = { 1, inner = { n = 1 } }
	local function key()
		keyCalls += 1
		return 1
	end
	local function getTbl()
		tblCalls += 1
		return tbl
	end

	tbl[key()] += 5
	t.assert.Eq(6, tbl[1])
	t.assert.Eq(1, keyCalls)

	getTbl().inner.n += 1
	t.assert.Eq(2, tbl.inner.n)
	t.assert.Eq(1, tblCalls)

	getTbl()[key()] ..= "x"
	t.assert.Eq("6x", tbl[1])
	t.assert.Eq(2, tblCalls)
	t.assert.Eq(2, keyCalls)

	tbl[1] = 10
	local a = 1
	a, tbl[key()] += 1, 5
	t.assert.Eq(2, a)
	t.assert.Eq(15, tbl[1])
	t.assert.Eq(3, keyCalls)
end

function opTests.testCompoundAssignTargetReadBeforeRhs()
	local tbl, other = { 1, 1 }, { 1 }
	local i = 1
	local function moveKey()
		i = 2
		return 10
	end
	tbl[i] += moveKey()
	t.assert.Eq(11, tbl[1])
	t.assert.Eq(1, tbl[2])

	local cur = tbl
	local function swapTable()
		cur = other
		return 5
	end
	cur[1] += swapTable()
	t.assert.Eq(16, tbl[1])
	t.assert.Eq(1, other[1])
end

function opTests.testCompoundAssignMulti()
	local a, b = 1, 2
	a, b += 10, 20
	t.assert.Eq(11, a)
	t.assert.Eq(22, b)

	local function two()
		return 3, 4
	end
	a, b += two(), 1
	t.assert.Eq(14, a)
	t.assert.Eq(23, b)
end

function opTests.testCompoundAssignTooFewValues()
	local fn, err = load("local a, b = 1, 2 local function f() return 1, 2 end a, b += f()")
	t.assert.Nil(fn)
	t.assert.Eq(true, err:find("compound assignment needs one value per target") ~= nil)

	fn, err = load("local a, b = 1, 2 a, b += 1")
	t.assert.Nil(fn)
	t.assert.Eq(true, err:find("compound assignment needs one value per target") ~= nil)
end

function opTests.testCompoundAssignSafeNavigation()
	local tbl = { n = 1, nested = { n = 1 } }
	local missing = nil
	local evaluated = false
	local function side()
		evaluated = true
		return 1
	end

	tbl?.n += 1
	tbl?.nested?.n += 2
	t.assert.Eq(2, tbl.n)
	t.assert.Eq(3, tbl.nested.n)

	missing?.n += side()
	tbl?.absent?.n += side()
	t.assert.Nil(missing)
	t.assert.Nil(tbl.absent)
	t.assert.Eq(false, evaluated)

	local a = 1
	a, missing?.n += 1, side()
	t.assert.Eq(2, a)
	t.assert.Eq(false, evaluated)

	t.assert.Error(function()
		missing?.a.b += 1
	end, "attempt to index")
end

function opTests.testCompoundAssignMetamethod()
	local mt = {
		__add = function(lhs, rhs)
			return lhs.v + rhs
		end,
	}
	local obj = setmetatable({ v = 5 }, mt)
	obj += 2
	t.assert.Eq(7, obj)
end

function opTests.testCompoundAssignNilErrors()
	t.assert.Error(function()
		local x = nil
		x += 1
	end, "attempt to perform arithmetic")
end

return opTests
