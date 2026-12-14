describe("short func", function()
	it("bare param", function()
		local inc = a -> a + 1
		assert.Eq(2, inc(1))
		assert.IsType(inc, "function")
	end)

	it("pipe params", function()
		local add = |a, b| -> a + b
		assert.Eq(5, add(2, 3))
		local one = |a| -> a * 2
		assert.Eq(8, one(4))
	end)

	it("no params", function()
		local answer = || -> 42
		assert.Eq(42, answer())

		local spaced = | | -> 42
		assert.Eq(42, spaced())

		local block = || -> do return 7 end
		assert.Eq(7, block())
	end)

	it("or operator still works", function()
		local a, b = nil, 2
		assert.Eq(2, a || b)
		assert.Eq(2, a or b)
		local pick = |x, y| -> x || y
		assert.Eq(2, pick(nil, 2))
	end)

	it("missing args are nil", function()
		local second = |a, b| -> b
		assert.Nil(second(1))
	end)

	it("varargs", function()
		local count = |...| -> select("#", ...)
		assert.Eq(3, count(1, nil, 3))
		assert.Eq(0, count())

		local rest = |a, ...| -> select("#", ...)
		assert.Eq(2, rest(1, 2, 3))
	end)

	it("do body", function()
		local abs = |n| -> do
			if n < 0 then
				return -n
			end
			return n
		end
		assert.Eq(3, abs(-3))
		assert.Eq(3, abs(3))

		local bare = n -> do return n * 10 end
		assert.Eq(50, bare(5))
	end)

	it("do body multiple returns", function()
		local swap = |a, b| -> do return b, a end
		local x, y = swap(1, 2)
		assert.Eq(2, x)
		assert.Eq(1, y)
	end)

	it("do body no return", function()
		local noop = || -> do end
		assert.Eq(0, select("#", noop()))
	end)

	it("expression body returns all call values", function()
		local function two()
			return 1, 2
		end
		local wrap = || -> two()
		local a, b = wrap()
		assert.Eq(1, a)
		assert.Eq(2, b)
		assert.Eq(2, select("#", wrap()))
	end)

	it("expression body paren truncates", function()
		local function two()
			return 1, 2
		end
		local wrap = || -> (two())
		assert.Eq(1, select("#", wrap()))
	end)

	it("expression body returns all varargs", function()
		local id = |...| -> ...
		local a, b, c = id(1, 2, 3)
		assert.Eq(1, a)
		assert.Eq(2, b)
		assert.Eq(3, c)
		assert.Eq(0, select("#", id()))
		assert.Eq(1, select("#", (|...| -> (...))(1, 2)))
	end)

	it("expression body tail call", function()
		local countdown
		countdown = n -> n == 0 ? "done" : countdown(n - 1)
		assert.Eq("done", countdown(10))

		local passthrough = |f, ...| -> f(...)
		assert.Eq(3, select("#", passthrough(function(...) return ... end, 1, 2, 3)))
	end)

	it("upvalues", function()
		local base = 10
		local addBase = a -> a + base
		assert.Eq(15, addBase(5))
		base = 20
		assert.Eq(25, addBase(5))

		local counter = 0
		local bump = || -> do counter += 1 end
		bump()
		bump()
		assert.Eq(2, counter)
	end)

	it("nested", function()
		local adder = a -> b -> a + b
		assert.Eq(7, adder(3)(4))

		local adder2 = |a| -> |b| -> a + b
		assert.Eq(7, adder2(3)(4))
	end)

	it("as argument", function()
		local list = { 3, 1, 2 }
		table.sort(list, |a, b| -> a > b)
		assert.Eq({ 3, 2, 1 }, list)

		local function apply(f, v)
			return f(v)
		end
		assert.Eq(9, apply(x -> x * x, 3))
	end)

	it("in table constructor", function()
		local ops = {
			double = x -> x * 2,
			pair = |a, b| -> a .. b,
			x -> x - 1,
		}
		assert.Eq(4, ops.double(2))
		assert.Eq("ab", ops.pair("a", "b"))
		assert.Eq(0, ops[1](1))
	end)

	it("body is full expression", function()
		local pick = |c, a, b| -> c ? a : b
		assert.Eq("y", pick(true, "y", "n"))
		assert.Eq("n", pick(false, "y", "n"))

		local default = v -> v ?? "none"
		assert.Eq("none", default(nil))
		assert.Eq(false, default(false))

		local both = |a, b| -> a and b or "neither"
		assert.Eq("neither", both(nil, 1))
	end)

	it("identifier without stabby is normal expression", function()
		local a = 5
		local b = a
		assert.Eq(5, b)
		assert.Eq(6, a + 1)
	end)

	it("global assignment", function()
		shortFnGlobal = x -> x + 100
		assert.Eq(101, shortFnGlobal(1))
		shortFnGlobal = nil
	end)

	it("parse errors", function()
		assert.SyntaxError("local f = |a| a + 1", "->")
		assert.SyntaxError("local f = |a| -> do return a", "end")
		assert.SyntaxError("local f = |a -> a", "|")
	end)
end)
