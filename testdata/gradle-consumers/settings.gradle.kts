pluginManagement {
    val pluginVersion: String by settings
    plugins {
        id("org.example.tool") version pluginVersion
    }
}
include(":core")
