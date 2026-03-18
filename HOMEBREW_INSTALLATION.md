# Homebrew Installation Guide for Cred-Share

## Prerequisites

1. **Create GitHub Repository**: 
   - Create a new repository at `https://github.com/yourusername/cred-share`
   - Push your code to the repository
   - Create a release with version tag (e.g., `v1.0.0`)

2. **Update Formula**: 
   - Replace `yourusername` with your actual GitHub username in the formula
   - Update the SHA256 hash after creating the release

## Installation Steps

### For Users

1. **Add the tap**:
   ```bash
   brew tap openchack/cred-share
   ```

2. **Install cred-share**:
   ```bash
   brew install cred-share
   ```

3. **Verify installation**:
   ```bash
   cred-share help
   ```

### For Maintainer (You)

1. **Create Homebrew Tap Repository**:
   ```bash
   mkdir homebrew-cred-share
   cd homebrew-cred-share
   git init
   mkdir Formula
   # Copy cred-share.rb to Formula/cred-share.rb
   git add Formula/cred-share.rb
   git commit -m "Add cred-share formula"
   git remote add origin https://github.com/openchack/homebrew-cred-share.git
   git push -u origin main
   ```

2. **Update Formula with Correct Hash**:
   ```bash
   # After creating a release, get the SHA256 hash
   curl -L https://github.com/openchack/cred-share/archive/refs/tags/v1.0.0.tar.gz | shasum -a 256
   
   # Update the sha256 in Formula/cred-share.rb
   # Then commit and push the update
   git add Formula/cred-share.rb
   git commit -m "Update cred-share to v1.0.0"
   git push
   ```

3. **Test Installation**:
   ```bash
   brew untap openchack/cred-share  # Remove if previously tapped
   brew tap openchack/cred-share
   brew install cred-share
   cred-share help
   ```

## Formula Updates

When you release new versions:

1. Create a new GitHub release with new tag (e.g., `v1.0.1`)
2. Get the new SHA256 hash
3. Update the version and SHA256 in the formula
4. Commit and push the changes
5. Users can update with: `brew upgrade cred-share`

## Files Created

- `cred-share.rb` - Homebrew formula file
- `homebrew-formula.rb` - Alternative formula for releases
- `.github/workflows/release.yml` - GitHub Actions for automatic releases

## Notes

- The formula will automatically build from source
- All dependencies are handled by Homebrew
- The binary is installed to `/usr/local/bin/cred-share` on macOS
- Users can also install from source if they prefer
