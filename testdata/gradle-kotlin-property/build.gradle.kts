subprojects {
    ext {
        set("codec.version", "2.3.1")
    }
    dependencies {
        implementation(platform("org.example:bom:${project.ext["codec.version"]}"))
        constraints {
            implementation("org.example:codec:${project.ext["codec.version"]}")
        }
        compileOnly("org.example:api:${property("apiVersion")}")
    }
}
