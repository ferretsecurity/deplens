Gem::Specification.new do |s|
  s.files = `git ls-files -- lib/*`.split("\n")
  s.files -= %W[/*file /#{File.basename(__FILE__)}]
  s.files.reject! { |line| line =~ /^(#|!)/ }
  s.description = <<~TEXT
    It's a sample.
    s.add_dependency "not-real"
  TEXT
  s.add_dependency "rack", "~> 3"
  s.add_development_dependency(%q<rake>.freeze, [">= 13"])
end
