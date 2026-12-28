module State.Changes.RemovedSessions exposing (RemovedSession, followsLanding, offersRemove, removals, removalsOf)

{-| The sessions the page shows as removed, and which sessions it offers to
remove. UnsentChanges.contents gives what is read here of the queue.
-}

import State.Changes.Change as Change exposing (Action(..), Change)
import State.Changes.Refusals as Refusals exposing (Refusals)
import State.Snapshot as Snapshot exposing (Snapshot)


{-| A session the page shows as removed, in place of its stack or under its Work
line: whether docket has yet to take the
remove, why it was refused, and whether it was pressed on the Work section.
-}
type alias RemovedSession =
    { session : String
    , name : String
    , project : String
    , unsent : Bool
    , refused : Maybe String
    , onWork : Bool
    }


{-| The name, or the session's id for a remove refused before names were kept.
-}
nameOr : String -> String -> String
nameOr session name =
    if name == "" then
        session

    else
        name


{-| The stacks that show as removed on this snapshot: those of a Remove that is
pending, or taken and not yet passed by the snapshot, and those of a refused
one. A taken Remove shows none while the snapshot holds a card of the session
that is neither sent, withdrawn nor named by the Remove.
-}
removals :
    Snapshot
    ->
        { q
            | landed : List Change
            , pending : List Change
            , refusals : Refusals
        }
    -> List RemovedSession
removals board queue =
    let
        removal : Bool -> Change -> Maybe RemovedSession
        removal unsent c =
            case c.action of
                Remove removed ->
                    Just { session = removed.session, name = removed.name, project = removed.project, unsent = unsent, refused = Nothing, onWork = removed.onWork }

                _ ->
                    Nothing

        named : List String
        named =
            List.concatMap Change.removedCards queue.landed

        hasUnnamed : RemovedSession -> Bool
        hasUnnamed r =
            board.sessions
                |> List.filter (\s -> s.session == r.session)
                |> List.concatMap Snapshot.liveCards
                |> List.any (\c -> not (List.member c.id named))

        asked : List RemovedSession
        asked =
            (List.filterMap (removal False) queue.landed
                |> List.filter (not << hasUnnamed)
            )
                ++ List.filterMap (removal True) queue.pending

        refused : List RemovedSession
        refused =
            Refusals.refusedRemoves queue.refusals
                |> List.filter (\removed -> not (List.any (\r -> r.session == removed.session) asked))
                |> List.map (\r -> { session = r.session, name = nameOr r.session r.name, project = r.project, unsent = False, refused = Just r.why, onWork = r.onWork })
    in
    asked ++ refused


{-| Whether docket says how the session's landing goes or that its tab can be
closed.
-}
followsLanding : Snapshot.Session -> Bool
followsLanding session =
    Snapshot.landingNote session /= Nothing || session.closable


{-| Whether the Work line of the session with this current id offers Remove: it
counts as idle, or it has a landing note or a closable tab and no thread. A
thread under a former id does not count.
-}
offersRemove : Snapshot -> String -> Bool
offersRemove board id =
    let
        hasThreads : Bool
        hasThreads =
            List.any (\s -> s.session == id && Snapshot.hasThreads s) board.sessions
    in
    List.any (\s -> s.session == id) (Snapshot.idleSessions board)
        || (List.any (\s -> s.session == id && followsLanding s) board.sessions && not hasThreads)


{-| The removals of the session with this current id, made under it or under a
former id of it.
-}
removalsOf : List Snapshot.Running -> List RemovedSession -> String -> List RemovedSession
removalsOf running shown id =
    List.filter (\r -> Snapshot.lineId running r.session == id) shown
