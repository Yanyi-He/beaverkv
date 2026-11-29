package raft

// TODO(M4): advance commitIndex to N only when a majority has matchIndex >= N
// AND log[N].Term == currentTerm. Prior-term entries become committed through
// a later current-term entry. Never count a peer merely because it is online.
// The apply loop must consume command and no-op entries in exact index order.
