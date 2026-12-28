---- MODULE receipt_monotonicity ----
EXTENDS Naturals, FiniteSets

CONSTANTS Recipients

VARIABLES fromMe, state

Rank(s) ==
    CASE s = "none"      -> 0
      [] s = "delivered" -> 1
      [] s = "read"      -> 2
      [] s = "played"    -> 3

Statuses == {"delivered", "read", "played"}

TypeOK ==
    /\ fromMe \in BOOLEAN
    /\ state \in [Recipients -> {"none", "delivered", "read", "played"}]

Init ==
    /\ fromMe \in BOOLEAN
    /\ state = [r \in Recipients |-> "none"]

UpsertReceipt(r, s) ==
    /\ fromMe' = fromMe
    /\ IF ~fromMe
       THEN state' = state
       ELSE IF Rank(s) > Rank(state[r])
            THEN state' = [state EXCEPT ![r] = s]
            ELSE state' = state

Next ==
    \E r \in Recipients, s \in Statuses : UpsertReceipt(r, s)

DeliveredCount == Cardinality({r \in Recipients : Rank(state[r]) >= 1})
ReadCount      == Cardinality({r \in Recipients : Rank(state[r]) >= 2})
PlayedCount    == Cardinality({r \in Recipients : Rank(state[r]) >= 3})

IncomingAlwaysZero ==
    ~fromMe => (DeliveredCount = 0 /\ ReadCount = 0 /\ PlayedCount = 0)

CountsOrdered ==
    /\ PlayedCount <= ReadCount
    /\ ReadCount <= DeliveredCount

MonotonicStep ==
    \A r \in Recipients : Rank(state'[r]) >= Rank(state[r])

Spec == Init /\ [][Next]_<<fromMe, state>>
====
