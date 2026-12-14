describe("continue keyword", function()
	it("continues in while loop", function()
		local seen = {}
		local i = 0
		while i < 5 do
			i = i + 1
			if i == 2 then continue end
			seen[#seen + 1] = i
		end
		assert.Eq(seen, { 1, 3, 4, 5 })
	end)

	it("continues in for num loop", function()
		local seen = {}
		for i = 1, 6 do
			if i % 2 == 0 then continue end
			seen[#seen + 1] = i
			if i == 5 then break end
		end
		assert.Eq(seen, { 1, 3, 5 })
	end)

	it("continues in for in loop", function()
		local seen = {}
		for i, v in ipairs({ 10, 20, 30, 40, 50 }) do
			if i % 2 == 0 then continue end
			seen[#seen + 1] = v
		end
		assert.Eq(seen, { 10, 30, 50 })
	end)

	it("continues in repeat loop", function()
		-- repeat's until condition is evaluated after the body, so continue must
		-- jump to the condition check, not back to the top of the body.
		local seen = {}
		local i = 0
		repeat
			i = i + 1
			if i == 2 then continue end
			seen[#seen + 1] = i
		until i >= 5
		assert.Eq(seen, { 1, 3, 4, 5 })
	end)

	it("continues only affects innermost loop", function()
		local seen = {}
		for a = 1, 3 do
			for b = 1, 3 do
				if b == 2 then continue end
				seen[#seen + 1] = a * 10 + b
			end
		end
		assert.Eq(seen, { 11, 13, 21, 23, 31, 33 })
	end)

	it("continues preserves per iteration closures for num", function()
		local fns = {}
		for i = 1, 4 do
			local x = i * 10
			fns[i] = function() return x end
			if i % 2 == 0 then continue end
		end
		assert.Eq(fns[1](), 10)
		assert.Eq(fns[2](), 20)
		assert.Eq(fns[3](), 30)
		assert.Eq(fns[4](), 40)
	end)

	it("continues preserves per iteration closures for in", function()
		local fns = {}
		for i, v in ipairs({ 10, 20, 30, 40 }) do
			local x = v
			fns[i] = function() return x end
			if i % 2 == 0 then continue end
		end
		assert.Eq(fns[1](), 10)
		assert.Eq(fns[2](), 20)
		assert.Eq(fns[3](), 30)
		assert.Eq(fns[4](), 40)
	end)

	it("continues in body ending with return", function()
		local function run()
			local fns = {}
			for i = 1, 3 do
				local v = i
				fns[#fns + 1] = function() return v end
				if i < 3 then continue end
				return fns
			end
		end
		local fns = run()
		assert.Eq(#fns, 3)
		assert.Eq(fns[1](), 1)
		assert.Eq(fns[2](), 2)
		assert.Eq(fns[3](), 3)
	end)

	it("continues before local", function()
		local seen = {}
		for i = 1, 3 do
			if i == 2 then continue end
			local v = i
			seen[#seen + 1] = v
		end
		assert.Eq({ 1, 3 }, seen)
	end)

	it("closes upvalues when continue is called", function()
		local fns, i = {}, 1

		local function callAll(fns)
			local res = {}
			for i, fn in ipairs(fns) do
				res[i] = fn()
			end
			return res
		end

		while true do
			local v = i
			fns[#fns + 1] = function() return v end
			if i >= 3 then break end
			i = i + 1
			continue
			error("oh no")
		end
		local _, _, _ = "a", "b", "c"
		assert.Eq({ 1, 2, 3 }, callAll(fns))
	end)
end)
