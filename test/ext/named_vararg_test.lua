describe("named vararg", function()
	it("collects into a table", function()
		local function f(...rest) return rest end
		local rest = f(1, 2, 3)
		assert.IsType(rest, "table")
		assert.Eq(3, #rest)
		assert.Eq(1, rest[1])
		assert.Eq(3, rest[3])
	end)

	it("comes after fixed params", function()
		local function f(a, b, ...rest) return a, b, rest end
		local a, b, rest = f(1, 2, 3, 4)
		assert.Eq(1, a)
		assert.Eq(2, b)
		assert.Eq(2, #rest)
		assert.Eq(3, rest[1])
		assert.Eq(4, rest[2])
	end)

	it("is empty when no extra args", function()
		local function f(a, ...rest) return a, rest end
		local a, rest = f(1)
		assert.Eq(1, a)
		assert.IsType(rest, "table")
		assert.Eq(0, #rest)

		local none, empty = f()
		assert.Nil(none)
		assert.IsType(empty, "table")
		assert.Eq(0, #empty)
	end)

	it("preserves nil holes", function()
		local function f(...rest) return rest[1], rest[2], rest[3] end
		local a, b, c = f(1, nil, 3)
		assert.Eq(1, a)
		assert.Nil(b)
		assert.Eq(3, c)
	end)

	it("allows unnamed dots", function()
		local function f(a, ...rest) return select("#", ...), ... end
		local count, first, second = f(1, 2, 3)
		assert.Eq(2, count)
		assert.Eq(2, first)
		assert.Eq(3, second)
	end)

	it("expands multiple returns", function()
		local function three() return 1, 2, 3 end
		local function f(...rest) return #rest end
		assert.Eq(3, f(three()))
		assert.Eq(4, f(0, three()))
		assert.Eq(2, f(0, (three())))
	end)

	it("supports method calls as well", function()
		local obj = { base = 10 }
		function obj:sum(...nums)
			local total = self.base
			for _, n in ipairs(nums) do
				total = total + n
			end
			return total
		end
		assert.Eq(16, obj:sum(1, 2, 3))
		assert.Eq(10, obj:sum())
	end)

	it("supports short function declarations", function()
		local count = |a, ...rest| -> #rest
		assert.Eq(2, count(1, 2, 3))
		assert.Eq(0, count(1))
	end)

	it("creates a table that is mutable and fresh", function()
		local function f(...rest)
			rest[1] = 99
			return rest
		end
		local first = f(1)
		local second = f(1)
		assert.Eq(99, first[1])
		assert.True(rawequal(first, second) == false)
	end)

	it("captures the params by closure", function()
		local function f(...rest)
			return function() return #rest end
		end
		assert.Eq(2, f(1, 2)())
	end)

	it("survives string.dump and load", function()
		local f = load(string.dump(function(a, ...rest)
			return a, #rest, rest[2]
		end))
		local a, n, second = f(1, "x", "y")
		assert.Eq(1, a)
		assert.Eq(2, n)
		assert.Eq("y", second)
	end)
end)
