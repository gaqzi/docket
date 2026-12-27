module Removals exposing (Removal, removals)

{-| The sessions the page shows as removed. Sync.contents gives what is read
here of the queue.
-}

import Board exposing (Board)
import Change exposing (Action(..), Change)
import Refusals exposing (Refusals)


{-| A session the page shows as removed, in place of its stack or under its Work
line: whether docket has yet to take the
remove, why it was refused, and whether it was pressed on the Work tab.
-}
type alias Removal =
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


{-| The stacks that show as removed on this board: those of a Remove that is
pending, or taken and not yet passed by the board, and those of a refused one. A
taken Remove shows none while the board holds a card of the session that is
neither sent, withdrawn nor named by the Remove.
-}
removals :
    Board
    ->
        { q
            | landed : List Change
            , pending : List Change
            , refusals : Refusals
        }
    -> List Removal
removals board queue =
    let
        removal : Bool -> Change -> Maybe Removal
        removal unsent c =
            case c.action of
                Remove removed ->
                    Just { session = removed.session, name = removed.name, project = removed.project, unsent = unsent, refused = Nothing, onWork = removed.onWork }

                _ ->
                    Nothing

        named : List String
        named =
            List.concatMap Change.removedCards queue.landed

        hasUnnamed : Removal -> Bool
        hasUnnamed r =
            board.sessions
                |> List.filter (\s -> s.session == r.session)
                |> List.concatMap Board.liveCards
                |> List.any (\c -> not (List.member c.id named))

        asked : List Removal
        asked =
            (List.filterMap (removal False) queue.landed
                |> List.filter (not << hasUnnamed)
            )
                ++ List.filterMap (removal True) queue.pending

        refused : List Removal
        refused =
            Refusals.refusedRemoves queue.refusals
                |> List.filter (\removed -> not (List.any (\r -> r.session == removed.session) asked))
                |> List.map (\r -> { session = r.session, name = nameOr r.session r.name, project = r.project, unsent = False, refused = Just r.why, onWork = r.onWork })
    in
    asked ++ refused
