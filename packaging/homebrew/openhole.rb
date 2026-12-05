class Openhole < Formula
  desc "Expose localhost to the internet with one command"
  homepage "https://openhole.dev"
  version "0.3.2"
  license "MIT"

  on_macos do
    on_intel do
      url "https://github.com/bablilayoub/openhole/releases/download/v#{version}/openhole-darwin-amd64"
      sha256 "a21975263a750f69a988994a091ba0e16aa1ae84b319602754a04849428e921e"
    end
    on_arm do
      url "https://github.com/bablilayoub/openhole/releases/download/v#{version}/openhole-darwin-arm64"
      sha256 "5371b45c513213f66d111e966ccd7052719950cc194cc405fea6e3dc1a03690c"
    end
  end

  on_linux do
    on_intel do
      url "https://github.com/bablilayoub/openhole/releases/download/v#{version}/openhole-linux-amd64"
      sha256 "fdec746a832003caea3308210859f393b45b7148c2787387e179193d6f237927"
    end
    on_arm do
      url "https://github.com/bablilayoub/openhole/releases/download/v#{version}/openhole-linux-arm64"
      sha256 "d4ae2634c895cf47758c9006d617497fb3f16844a4123c228f7a0489165980ea"
    end
  end

  def install
    if OS.mac?
      arch = Hardware::CPU.arm? ? "arm64" : "amd64"
      bin.install "openhole-darwin-#{arch}" => "openhole"
    else
      arch = Hardware::CPU.arm? ? "arm64" : "amd64"
      bin.install "openhole-linux-#{arch}" => "openhole"
    end
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/openhole --version")
  end
end
