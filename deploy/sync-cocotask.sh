#!/bin/sh
# Run a trusted installed copy. Never check out or execute mirrored code.
set -eu
umask 077
export GIT_TERMINAL_PROMPT=0
export GIT_SSH_COMMAND='ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o ConnectTimeout=15'
state="$HOME/.local/state/fansbbs-mirror"
mkdir -p "$state"
exec 9>"$state/lock"
flock -n 9 || exit 0
cd "$state"
if [ ! -d repo.git ]; then git init --bare -q repo.git; fi
cd repo.git
git fetch -q --no-tags --prune git@github.com:connermo/FansBBS.git \
  'refs/heads/master:refs/heads/master' 'refs/tags/v*:refs/tags/v*'
# Never force-push or delete remote refs. Divergence needs human review.
git push --porcelain ssh://git@git.cocotask.com:8222/connermo/fansbbs.git \
  'refs/heads/master:refs/heads/master' 'refs/tags/v*:refs/tags/v*'
