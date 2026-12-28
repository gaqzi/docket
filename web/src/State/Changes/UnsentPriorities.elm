module State.Changes.UnsentPriorities exposing (Change, Queue, choose, counting, decoder, discardRestored, empty, encode, fromStorage, laidOver, progress, read, refusal, reply, restored, settles, tick, toSend, unsent, writes)

{-| The priorities the owner set on their way to docket: sent one at a time,
oldest first, each until docket takes it or refuses it, and laid over the
backlog meanwhile. The pending ones are also kept in the page's storage, beside
the threads' changes, so that a reloaded page sends them. Every function here is
pure; the page sends and stores what they return.
-}

import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import State.Changes.Change as Change
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot.Backlog as Backlog


{-| One bead's priority as the owner set it.
-}
type alias Change =
    { id : String
    , bead : String
    , project : String
    , priority : Int
    }


type alias Landed =
    { seq : Int
    , change : Change
    }


{-| The head of the pending changes is out, or waits this many seconds to be
sent again.
-}
type Phase
    = Out
    | Waiting Int


{-| pending is oldest first; landed holds the changes docket took that the
backlog held does not show yet; refusals holds by project and bead id why the
last change was refused. A paused queue was restored from a report and never
sends its changes.
-}
type Queue
    = Queue
        { made : Int
        , pending : List Change
        , landed : List Landed
        , refusals : Dict ( String, String ) String
        , phase : Phase
        , failures : Int
        , paused : Bool
        }


empty : Queue
empty =
    Queue { made = 0, pending = [], landed = [], refusals = Dict.empty, phase = Out, failures = 0, paused = False }


{-| The queue of a page that finds this in storage: the priority changes of a
JSON array, oldest first. Any other entry, as a thread's change, is skipped, and
a value that is no array holds none.
-}
fromStorage : String -> Queue
fromStorage text =
    let
        (Queue fresh) =
            empty
    in
    Queue
        { fresh
            | pending =
                Decode.decodeString (Decode.list Decode.value) text
                    |> Result.withDefault []
                    |> List.filterMap (Decode.decodeValue changeDecoder >> Result.toMaybe)
        }


{-| What to write to storage when the queue goes from the first to the second:
`{"remove": id}` for a change no longer pending and `{"add": change}` for a new
one. A paused queue never writes, and counts as empty when the queue goes on
from it.
-}
writes : Queue -> Queue -> List Encode.Value
writes (Queue before) (Queue after) =
    if after.paused then
        []

    else
        let
            old : List Change
            old =
                if before.paused then
                    []

                else
                    before.pending

            notIn : List Change -> Change -> Bool
            notIn changes c =
                not (List.any (\other -> other.id == c.id) changes)
        in
        List.map (\c -> Encode.object [ ( "remove", Encode.string c.id ) ]) (List.filter (notIn after.pending) old)
            ++ List.map (\c -> Encode.object [ ( "add", encodeChange c ) ]) (List.filter (notIn old) after.pending)


{-| The pending change to send without a new one being made: the head, unless it
waits to be sent again or the queue is paused.
-}
toSend : Queue -> Maybe Change
toSend (Queue queue) =
    if queue.paused || queue.phase /= Out then
        Nothing

    else
        List.head queue.pending


{-| Adds the owner's priority for a bead and forgets why its last one was
refused; returns the queue and the change to send now, if any.
-}
choose : String -> Backlog.Ref -> Int -> Queue -> ( Queue, Maybe Change )
choose page ref priority (Queue queue) =
    let
        added : Change
        added =
            { id = page ++ ":p" ++ String.fromInt (queue.made + 1), bead = ref.id, project = ref.project, priority = priority }
    in
    ( Queue
        { queue
            | made = queue.made + 1
            , pending = queue.pending ++ [ added ]
            , refusals = Dict.remove ( ref.project, ref.id ) queue.refusals
        }
    , if List.isEmpty queue.pending then
        Just added

      else
        Nothing
    )


{-| Applies the reply to the attempt at the change with this id, on a page whose
backlog was read at seq `readAt`. Nothing when that change is not the one out;
otherwise the queue and the next change to send, if any.
-}
reply : String -> Change.Reply -> Int -> Queue -> Maybe ( Queue, Maybe Change )
reply id outcome readAt (Queue queue) =
    case queue.pending of
        head :: rest ->
            if head.id /= id then
                Nothing

            else
                let
                    answered : { made : Int, pending : List Change, landed : List Landed, refusals : Dict ( String, String ) String, phase : Phase, failures : Int, paused : Bool }
                    answered =
                        { queue | pending = rest, phase = Out, failures = 0 }
                in
                case outcome of
                    Change.Failed ->
                        let
                            failures : Int
                            failures =
                                queue.failures + 1
                        in
                        Just ( Queue { queue | failures = failures, phase = Waiting (UnsentChanges.retryWait failures) }, Nothing )

                    Change.Landed seq ->
                        let
                            landed : List Landed
                            landed =
                                if seq > readAt then
                                    queue.landed ++ [ { seq = seq, change = head } ]

                                else
                                    queue.landed
                        in
                        Just ( Queue { answered | landed = landed }, List.head rest )

                    Change.Refused why ->
                        Just ( Queue { answered | refusals = Dict.insert ( head.project, head.bead ) why queue.refusals }, List.head rest )

        [] ->
            Nothing


{-| Counts down one second; returns the head to send again when the wait ends.
-}
tick : Queue -> ( Queue, Maybe Change )
tick (Queue queue) =
    case ( queue.paused, queue.phase ) of
        ( False, Waiting seconds ) ->
            if seconds <= 1 then
                ( Queue { queue | phase = Out }, List.head queue.pending )

            else
                ( Queue { queue | phase = Waiting (seconds - 1) }, Nothing )

        _ ->
            ( Queue queue, Nothing )


{-| Whether a wait is counting down, so that the page ticks it.
-}
counting : Queue -> Bool
counting (Queue queue) =
    queue.phase /= Out && not queue.paused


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


{-| Whether a backlog read at this seq holds a change the queue still lays over.
-}
settles : Int -> Queue -> Bool
settles seq (Queue queue) =
    List.any (\l -> l.seq <= seq) queue.landed


{-| Forgets the landed changes a backlog read at this seq holds.
-}
read : Int -> Queue -> Queue
read seq (Queue queue) =
    Queue { queue | landed = List.filter (\l -> l.seq > seq) queue.landed }


{-| A project as the page draws it. A confirmed change moves its bead to its
place by priority, then id, as docket lists beads; one not yet confirmed only
shows on its bead.
-}
laidOver : Queue -> Backlog.Project -> Backlog.Project
laidOver (Queue queue) project =
    let
        confirmed : Dict String Int
        confirmed =
            priorities project.project (List.map .change queue.landed)

        placed : List Backlog.Item
        placed =
            if Dict.isEmpty confirmed then
                project.beads

            else
                List.sortBy (\item -> ( item.priority, item.id )) (List.map (withPriority confirmed) project.beads)
    in
    { project | beads = List.map (withPriority (priorities project.project queue.pending)) placed }


{-| The newest of the changes' priorities for each bead of the project.
-}
priorities : String -> List Change -> Dict String Int
priorities project changes =
    changes
        |> List.filter (\c -> c.project == project)
        |> List.map (\c -> ( c.bead, c.priority ))
        |> Dict.fromList


withPriority : Dict String Int -> Backlog.Item -> Backlog.Item
withPriority set item =
    { item | priority = Maybe.withDefault item.priority (Dict.get item.id set) }


{-| Whether a change to the bead is not yet taken.
-}
unsent : Backlog.Ref -> Queue -> Bool
unsent ref (Queue queue) =
    List.any (\c -> c.project == ref.project && c.bead == ref.id) queue.pending


{-| Why the bead's last change was refused, if it was.
-}
refusal : Backlog.Ref -> Queue -> Maybe String
refusal ref (Queue queue) =
    Dict.get ( ref.project, ref.id ) queue.refusals


{-| A report's saved queue on the live page: shown as saved, paused, and
numbering new changes as the live page does.
-}
restored : Queue -> Queue -> Queue
restored (Queue live) (Queue saved) =
    Queue { saved | made = live.made, paused = True }


{-| The queue the owner's change acts on: a restored one loses its pending
changes; any other is unchanged.
-}
discardRestored : Queue -> Queue
discardRestored (Queue queue) =
    if queue.paused then
        Queue { queue | pending = [], phase = Out, failures = 0, paused = False }

    else
        Queue queue


{-| The queue as a report keeps it; Nothing when it is empty.
-}
encode : Queue -> Maybe Encode.Value
encode (Queue queue) =
    if Queue queue == empty then
        Nothing

    else
        Just
            (Encode.object
                [ ( "made", Encode.int queue.made )
                , ( "pending", Encode.list encodeChange queue.pending )
                , ( "landed", Encode.list encodeLanded queue.landed )
                , ( "refusals", Encode.list encodeRefusal (Dict.toList queue.refusals) )
                , ( "wait", Encode.int (Maybe.withDefault 0 (progress (Queue queue)).wait) )
                , ( "failures", Encode.int queue.failures )
                , ( "paused", Encode.bool queue.paused )
                ]
            )


encodeChange : Change -> Encode.Value
encodeChange c =
    Encode.object
        [ ( "id", Encode.string c.id )
        , ( "bead", Encode.string c.bead )
        , ( "project", Encode.string c.project )
        , ( "priority", Encode.int c.priority )
        ]


encodeLanded : Landed -> Encode.Value
encodeLanded landed =
    Encode.object [ ( "seq", Encode.int landed.seq ), ( "change", encodeChange landed.change ) ]


encodeRefusal : ( ( String, String ), String ) -> Encode.Value
encodeRefusal ( ( project, bead ), why ) =
    Encode.object [ ( "project", Encode.string project ), ( "bead", Encode.string bead ), ( "why", Encode.string why ) ]


{-| Reads back what encode wrote.
-}
decoder : Decoder Queue
decoder =
    Decode.map7
        (\made held landed refusals wait failures paused ->
            Queue
                { made = made
                , pending = held
                , landed = landed
                , refusals = Dict.fromList refusals
                , phase =
                    if wait == 0 then
                        Out

                    else
                        Waiting wait
                , failures = failures
                , paused = paused
                }
        )
        (Decode.field "made" Decode.int)
        (Decode.field "pending" (Decode.list changeDecoder))
        (Decode.field "landed" (Decode.list (Decode.map2 Landed (Decode.field "seq" Decode.int) (Decode.field "change" changeDecoder))))
        (Decode.field "refusals" (Decode.list refusalDecoder))
        (Decode.field "wait" Decode.int)
        (Decode.field "failures" Decode.int)
        (Decode.field "paused" Decode.bool)


changeDecoder : Decoder Change
changeDecoder =
    Decode.map4 Change
        (Decode.field "id" Decode.string)
        (Decode.field "bead" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "priority" Decode.int)


refusalDecoder : Decoder ( ( String, String ), String )
refusalDecoder =
    Decode.map3 (\project bead why -> ( ( project, bead ), why ))
        (Decode.field "project" Decode.string)
        (Decode.field "bead" Decode.string)
        (Decode.field "why" Decode.string)
