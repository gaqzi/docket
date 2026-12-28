module Page.SyncLine exposing (progress, sentence, unsentChanges)

{-| The words of the sync line: how many changes are on their way, and how long
the next attempt waits.
-}

import State.Changes.UnsentChanges exposing (Phase(..), Queue(..))
import State.Changes.UnsentPriorities as UnsentPriorities


{-| How many changes are not yet taken, and the seconds until the next attempt
while one waits.
-}
progress : Queue -> { count : Int, wait : Maybe Int }
progress (Queue queue) =
    { count = List.length queue.pending
    , wait =
        case queue.phase of
            Out ->
                Nothing

            Waiting seconds ->
                Just seconds
    }


{-| The line for this many changes not yet taken, waiting this long; Nothing
when there is none.
-}
sentence : { count : Int, wait : Maybe Int } -> Maybe String
sentence unsent =
    case unsent.count of
        0 ->
            Nothing

        count ->
            let
                changes : String
                changes =
                    if count == 1 then
                        "1 change"

                    else
                        String.fromInt count ++ " changes"
            in
            case unsent.wait of
                Nothing ->
                    Just ("Sending " ++ changes ++ "…")

                Just seconds ->
                    let
                        waits : String
                        waits =
                            if count == 1 then
                                " waits"

                            else
                                " wait"
                    in
                    Just ("No connection: " ++ changes ++ waits ++ " to send. Retrying in " ++ String.fromInt seconds ++ " s.")


{-| The changes of both queues not yet taken, and the shorter of their waits.
-}
unsentChanges : { page | sync : Queue, priorities : UnsentPriorities.Queue } -> { count : Int, wait : Maybe Int }
unsentChanges model =
    let
        threads : { count : Int, wait : Maybe Int }
        threads =
            progress model.sync

        priorities : { count : Int, wait : Maybe Int }
        priorities =
            UnsentPriorities.progress model.priorities
    in
    { count = threads.count + priorities.count
    , wait = List.minimum (List.filterMap identity [ threads.wait, priorities.wait ])
    }
