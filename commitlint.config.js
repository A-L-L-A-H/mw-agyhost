module.exports = {
  extends: ['@commitlint/config-conventional'],
  ignores: [
    (commit) => /^Merge /i.test(commit),
    (commit) => /^Revert /i.test(commit),
  ],
  rules: {
    'body-max-line-length': [0],
    'footer-max-line-length': [0],
    // Squash-merged PR titles routinely land near 110 characters once the
    // "(#NN)" suffix is appended. 120 keeps the rule meaningful for hand-written
    // commits without blocking automated merges. Release/PR tooling strips the
    // suffix from the changelog, so nothing downstream depends on 100.
    'header-max-length': [2, 'always', 120],
  },
};
