class Diskovaai < Formula
  desc "Open source AI coding agent for terminal, server, and IDE"
  homepage "https://github.com/diskovaai/diskovaai"
  version "0.1.0"
  license "MIT"

  on_macos do
    if Hardware::CPU.intel?
      url "https://github.com/diskovaai/diskovaai/releases/download/v0.1.0/diskovaai_0.1.0_darwin_amd64.tar.gz"
      sha256 "PLACEHOLDER"

      def install
        bin.install "diskovaai"
        bin.install "diskovaai-server"
      end
    end

    if Hardware::CPU.arm?
      url "https://github.com/diskovaai/diskovaai/releases/download/v0.1.0/diskovaai_0.1.0_darwin_arm64.tar.gz"
      sha256 "PLACEHOLDER"

      def install
        bin.install "diskovaai"
        bin.install "diskovaai-server"
      end
    end
  end

  on_linux do
    if Hardware::CPU.intel?
      url "https://github.com/diskovaai/diskovaai/releases/download/v0.1.0/diskovaai_0.1.0_linux_amd64.tar.gz"
      sha256 "PLACEHOLDER"

      def install
        bin.install "diskovaai"
        bin.install "diskovaai-server"
      end
    end

    if Hardware::CPU.arm?
      url "https://github.com/diskovaai/diskovaai/releases/download/v0.1.0/diskovaai_0.1.0_linux_arm64.tar.gz"
      sha256 "PLACEHOLDER"

      def install
        bin.install "diskovaai"
        bin.install "diskovaai-server"
      end
    end
  end

  test do
    assert_match "diskovaai", shell_output("#{bin}/diskovaai --help")
  end
end
