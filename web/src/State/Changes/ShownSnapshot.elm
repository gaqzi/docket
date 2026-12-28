module State.Changes.ShownSnapshot exposing (calledNow, cardsOf, drawnBoard, drawnCard, drawnSession, isLocked, markCards, removalOf, removedStacks, shownOn, stackRemovals, workLineId)

{-| The snapshot with the owner's changes laid over it, as the page draws it.
Every function here is pure.
-}

import Dict exposing (Dict)
import State.Changes.Change as Change exposing (Action(..))
import State.Changes.ChangedThreads as ChangedThreads
import State.Changes.RemovedSessions as RemovedSessions
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot exposing (Card, Session, Snapshot, Status(..))


{-| What the session's stack calls it, with the owner's new name for it.
-}
calledNow : { page | sync : UnsentChanges.Queue } -> Session -> String
calledNow model session =
    Maybe.withDefault (headingOf session) (Dict.get session.session (newNames model.sync))


{-| Draws up the marks of the model's queue over its snapshot. A mark that did
not change stays the very same value, so that typing does not redraw its card.
-}
markCards : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark } -> { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark }
markCards model =
    let
        keepHeld : String -> ChangedThreads.Mark -> ChangedThreads.Mark
        keepHeld id mark =
            case Dict.get id model.marks of
                Just held ->
                    if held == mark then
                        held

                    else
                        mark

                Nothing ->
                    mark
    in
    { model | marks = Dict.map keepHeld (ChangedThreads.marks (cardsOf model.board) (UnsentChanges.contents model.sync)) }


{-| The card as the page draws it, with the owner's changes laid over it.
-}
drawnCard : { page | marks : Dict String ChangedThreads.Mark } -> Card -> Card
drawnCard model card =
    Dict.get card.id model.marks
        |> Maybe.map .card
        |> Maybe.withDefault card


{-| The snapshot as the page draws it, without the sessions shown as removed.
One whose removal was made under a former id stays, but does not count as idle
while that removal is pending or taken.
-}
drawnBoard : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark } -> Snapshot
drawnBoard model =
    let
        board : Snapshot
        board =
            withNewNames model.sync model.board

        removals : List RemovedSessions.RemovedSession
        removals =
            RemovedSessions.removals model.board (UnsentChanges.contents model.sync)

        unflagRemoved : Session -> Session
        unflagRemoved session =
            if List.any (\r -> r.refused == Nothing) (RemovedSessions.removalsOf board.running removals session.session) then
                { session | idleSince = Nothing }

            else
                session
    in
    { board
        | sessions =
            board.sessions
                |> List.filter (\s -> removalOf model s.session == Nothing)
                |> List.map (drawnSession model >> unflagRemoved)
    }


{-| The session with its cards as the page draws them. Its tab stays closable
while a close of it is not yet taken, also when docket has closed it and the
reply was lost, so that the Work line stays to say the close is not sent.
-}
drawnSession : { page | sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark } -> Session -> Session
drawnSession model session =
    { session
        | cards = List.map (drawnCard model) session.cards
        , closable = session.closable || UnsentChanges.closeUnsent session.session model.sync
    }


isLocked : { page | marks : Dict String ChangedThreads.Mark } -> String -> Bool
isLocked model card =
    Dict.get card model.marks
        |> Maybe.map .locked
        |> Maybe.withDefault False


{-| The project and session of each stack the queue shows as removed.
-}
removedStacks : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark } -> List ( String, String )
removedStacks model =
    List.map (\removal -> ( removal.project, removal.session )) (stackRemovals model)


{-| The removals that have a line on the Threads section: not one made on the
Work section of a session without threads, as that had no stack.
-}
stackRemovals : { page | board : Snapshot, sync : UnsentChanges.Queue, marks : Dict String ChangedThreads.Mark } -> List RemovedSessions.RemovedSession
stackRemovals model =
    let
        hasThreads : String -> Bool
        hasThreads session =
            List.any (\s -> s.session == session && Snapshot.hasThreads (drawnSession model s)) model.board.sessions
    in
    RemovedSessions.removals model.board (UnsentChanges.contents model.sync)
        |> List.filter (\removal -> not removal.onWork || hasThreads removal.session)


{-| The removal the page shows in the session's place, if it shows one.
-}
removalOf : { page | board : Snapshot, sync : UnsentChanges.Queue } -> String -> Maybe RemovedSessions.RemovedSession
removalOf model session =
    RemovedSessions.removals model.board (UnsentChanges.contents model.sync)
        |> List.filter (\removal -> removal.session == session)
        |> List.head


{-| What the card shows of its state; open when the snapshot does not hold it.
-}
shownOn : { page | board : Snapshot, marks : Dict String ChangedThreads.Mark } -> String -> Change.Shown
shownOn model id =
    cardsOf model.board
        |> List.filter (\c -> c.id == id)
        |> List.head
        |> Maybe.map (drawnCard model >> (\c -> { status = c.status, answer = c.answer }))
        |> Maybe.withDefault { status = Open, answer = "" }


{-| The element id of a session's line under a project on the Work section.
-}
workLineId : String -> String -> String
workLineId projectName session =
    "work-line/" ++ projectName ++ "/" ++ session


cardsOf : Snapshot -> List Card
cardsOf board =
    List.concatMap .cards board.sessions


{-| What the session's stack calls it: its name, else its id.
-}
headingOf : Session -> String
headingOf session =
    Maybe.withDefault session.session session.name


{-| By session, the last name the owner gave it that the snapshot does not show
yet.
-}
newNames : UnsentChanges.Queue -> Dict String String
newNames queue =
    UnsentChanges.unshown queue
        |> List.filterMap
            (\c ->
                case c.action of
                    Rename renamed ->
                        Just ( renamed.session, renamed.name )

                    _ ->
                        Nothing
            )
        |> Dict.fromList


{-| The snapshot with its sessions called what newNames gives them.
-}
withNewNames : UnsentChanges.Queue -> Snapshot -> Snapshot
withNewNames queue board =
    let
        names : Dict String String
        names =
            newNames queue

        nameOf : String -> String -> String
        nameOf session before =
            Maybe.withDefault before (Dict.get session names)
    in
    if Dict.isEmpty names then
        board

    else
        { board
            | running = List.map (\r -> { r | name = nameOf r.session r.name }) board.running
            , sessions = List.map (\s -> { s | name = Maybe.map Just (Dict.get s.session names) |> Maybe.withDefault s.name }) board.sessions
            , units = List.map (\u -> { u | sessionName = nameOf (Snapshot.lineId board.running u.session) u.sessionName }) board.units
        }
