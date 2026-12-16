package example

object Deps {
    private const val version = "1.2"
    object Nested {
        const val json = "example:json:$version"
        const val unused = "example:unused:2"
    }
}
