configurations.configureEach {
    resolutionStrategy {
        force("org.example:codec:1.3")
    }
    resolutionStrategy.force("org.example:core:$coreVersion")
}
