local tmpl = require("internal.runtime.lib.tmpl")

describe("tmpl lib", function()
	it("renders a simple template", function()
		local render = tmpl.parse("Hello <%= name %>")
		local actual = render({ name = "tim" })
		local expected = "Hello tim"
		assert.Eq(expected, actual)
	end)

	it("can render", function()
		local actual = tmpl.render("Hello <%= name %>", { name = "tim" })
		local expected = "Hello tim"
		assert.Eq(expected, actual)
	end)

	it("allows logic in tmpl", function()
		local render = tmpl.parse("Hello <% if showName then %><%= name %><% else %><%= anonName %><% end %>")
		local actual = render({
			showName = false,
			name = "tim",
			anonName = "buddy",
		})
		local expected = "Hello buddy"
		assert.Eq(expected, actual)
	end)
end)
