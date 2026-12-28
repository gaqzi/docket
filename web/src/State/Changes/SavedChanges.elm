module State.Changes.SavedChanges exposing (encode, fromStorage, writes)

{-| The queue as the page's storage and a report keep it. UnsentChanges.decoder
reads back what a report keeps.
-}

import Dict exposing (Dict)
import Json.Decode as Decode
import Json.Encode as Encode
import Set exposing (Set)
import State.Changes.Change as Change exposing (Change)
import State.Changes.Refusals as Refusals
import State.Changes.SessionMessages as SessionMessages
import State.Changes.UnsentChanges as UnsentChanges exposing (LandedChange, Phase(..), Queue(..))


{-| The queue of a page that finds this in storage: the changes of a JSON array,
oldest first, pending under their stored ids. An entry that is no change is
skipped, and a value that is no array holds none.
-}
fromStorage : String -> Queue
fromStorage text =
    let
        changes : List Change
        changes =
            Decode.decodeString (Decode.list Decode.value) text
                |> Result.withDefault []
                |> List.filterMap (Decode.decodeValue Change.changeDecoder >> Result.toMaybe)

        (Queue fresh) =
            UnsentChanges.empty
    in
    Queue
        { fresh
            | pending = changes
            , past = List.reverse (List.filter (\c -> (Change.about c.action).past) changes)
            , stored = Set.fromList (List.map .id changes)
        }


{-| What to write to storage when the queue goes from the first to the second:
`{"remove": id}` for a change no longer pending, `{"add": change}` for a new one
and `{"replace": change}` for one that changed. A paused queue never writes, and
counts as empty when the queue goes on from it.
-}
writes : Queue -> Queue -> List Encode.Value
writes (Queue before) (Queue after) =
    if after.paused then
        []

    else
        let
            byId : List Change -> Dict String Change
            byId changes =
                Dict.fromList (List.map (\c -> ( c.id, c )) changes)

            old : Dict String Change
            old =
                if before.paused then
                    Dict.empty

                else
                    byId before.pending

            new : Dict String Change
            new =
                byId after.pending

            removed : List Encode.Value
            removed =
                Dict.keys (Dict.diff old new)
                    |> List.map (\id -> Encode.object [ ( "remove", Encode.string id ) ])

            written : Change -> Maybe Encode.Value
            written c =
                case Dict.get c.id old of
                    Nothing ->
                        Just (Encode.object [ ( "add", Change.encodeChange c ) ])

                    Just held ->
                        if held == c then
                            Nothing

                        else
                            Just (Encode.object [ ( "replace", Change.encodeChange c ) ])
        in
        removed ++ List.filterMap written after.pending


{-| The queue as a report keeps it; Nothing when it is empty.
-}
encode : Queue -> Maybe Encode.Value
encode whole =
    let
        (Queue queue) =
            withoutKeys whole
    in
    if Queue queue == UnsentChanges.empty then
        Nothing

    else
        Just
            (Encode.object
                ([ ( "made", Encode.int queue.made )
                 , ( "pending", Encode.list Change.encodeChange queue.pending )
                 , ( "landed", Encode.list encodeLanded queue.landed )
                 , ( "past", Encode.list Change.encodeChange queue.past )
                 , ( "wait"
                   , case queue.phase of
                        Out ->
                            Encode.int 0

                        Waiting seconds ->
                            Encode.int seconds
                   )
                 , ( "failures", Encode.int queue.failures )
                 , ( "paused", Encode.bool queue.paused )
                 ]
                    ++ encodeStored queue.stored
                    ++ Refusals.encode queue.refusals
                    ++ (if List.isEmpty queue.refusedMessages then
                            []

                        else
                            [ ( "refusedMessages", Encode.list SessionMessages.encodeRefusedMessage queue.refusedMessages ) ]
                       )
                )
            )


{-| The queue with the keys of every Notify's device blank, for a report; what
goes to storage keeps them.
-}
withoutKeys : Queue -> Queue
withoutKeys (Queue queue) =
    Queue
        { queue
            | pending = List.map Change.withoutKeys queue.pending
            , landed = List.map (\landed -> { landed | change = Change.withoutKeys landed.change }) queue.landed
            , refusals = Refusals.withoutKeys queue.refusals
        }


{-| What a queue keeps of stored changes; nothing for a page that found none.
-}
encodeStored : Set String -> List ( String, Encode.Value )
encodeStored stored =
    if Set.isEmpty stored then
        []

    else
        [ ( "stored", Encode.set Encode.string stored ) ]


encodeLanded : LandedChange -> Encode.Value
encodeLanded landed =
    Encode.object [ ( "seq", Encode.int landed.seq ), ( "change", Change.encodeChange landed.change ) ]
