module Threads.PageOrder exposing (PageOrder, decoder, empty, encode, groupKeys, update, updateKeeping)

{-| The order the page keeps: project, then session id, then source groups
(the source and the ids of its cards). It is held in memory only. A project,
stack, group or card that appears goes after every one of its kind already
shown, so the card the owner is answering does not move. The cards of a group
have the same source and the same topic.
-}

import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Set exposing (Set)
import State.Snapshot as Snapshot


type alias PageOrder =
    List ( String, List ( String, List ( String, List String ) ) )


empty : PageOrder
empty =
    []


{-| The order as the report keeps it, so a restored page draws it as the owner saw it.
-}
encode : PageOrder -> Encode.Value
encode order =
    Encode.list
        (\( project, stacks ) ->
            Encode.object
                [ ( "project", Encode.string project )
                , ( "stacks"
                  , Encode.list
                        (\( session, groupList ) ->
                            Encode.object
                                [ ( "session", Encode.string session )
                                , ( "groups"
                                  , Encode.list
                                        (\( source, ids ) ->
                                            Encode.object
                                                [ ( "source", Encode.string source )
                                                , ( "ids", Encode.list Encode.string ids )
                                                ]
                                        )
                                        groupList
                                  )
                                ]
                        )
                        stacks
                  )
                ]
        )
        order


decoder : Decoder PageOrder
decoder =
    Decode.list
        (Decode.map2 Tuple.pair
            (Decode.field "project" Decode.string)
            (Decode.field "stacks"
                (Decode.list
                    (Decode.map2 Tuple.pair
                        (Decode.field "session" Decode.string)
                        (Decode.field "groups"
                            (Decode.list
                                (Decode.map2 Tuple.pair
                                    (Decode.field "source" Decode.string)
                                    (Decode.field "ids" (Decode.list Decode.string))
                                )
                            )
                        )
                    )
                )
            )
        )


threadsOf : Snapshot.Session -> List Snapshot.Card
threadsOf session =
    List.filter (not << Snapshot.isGone) session.cards


{-| Brings the order up to the sessions: a session without threads is dropped, and
what is new is added after what stays, in the snapshot's order.
-}
update : List Snapshot.Session -> PageOrder -> PageOrder
update =
    updateKeeping []


{-| As update, but the stacks named by project and session stay, or are added,
whatever the snapshot holds of them.
-}
updateKeeping : List ( String, String ) -> List Snapshot.Session -> PageOrder -> PageOrder
updateKeeping keep sessions order =
    let
        kept : Snapshot.Session -> Bool
        kept s =
            List.member ( s.project, s.session ) keep

        onBoard : List ( ( String, String ), List Snapshot.Card )
        onBoard =
            List.filterMap
                (\s ->
                    if Snapshot.hasThreads s || kept s then
                        Just ( ( s.project, s.session ), threadsOf s )

                    else
                        Nothing
                )
                sessions

        live : List ( ( String, String ), List Snapshot.Card )
        live =
            onBoard
                ++ (keep
                        |> List.filter (\key -> not (List.any (\( held, _ ) -> held == key) onBoard))
                        |> List.map (\key -> ( key, [] ))
                   )

        projects : List String
        projects =
            shownFirst (List.map Tuple.first order)
                (unique (List.map .project sessions ++ List.map Tuple.first keep)
                    |> List.filter (\project -> List.any (\( ( held, _ ), _ ) -> held == project) live)
                )
    in
    List.map
        (\project ->
            ( project
            , lane (Maybe.withDefault [] (lookup project order))
                (live
                    |> List.filter (\( ( held, _ ), _ ) -> held == project)
                    |> List.map (\( ( _, id ), cards ) -> ( id, cards ))
                )
            )
        )
        projects


{-| For every card id in the order, the key of its group, which tells the group
apart from every other. A group keeps the key one of its cards had; one with
none takes its first card's id. Kept keys are given out first, and a key already
taken is lengthened until it is not. A new group also takes no key that was in
use before, so it is not mistaken for the group that had it.
-}
groupKeys : Dict String String -> PageOrder -> Dict String String
groupKeys previous order =
    let
        cardIds : List (List String)
        cardIds =
            order
                |> List.concatMap Tuple.second
                |> List.concatMap Tuple.second
                |> List.map Tuple.second

        had : List String -> Maybe String
        had ids =
            List.head (List.filterMap (\id -> Dict.get id previous) ids)

        kept : List ( String, List String )
        kept =
            List.filterMap (\ids -> Maybe.map (\key -> ( key, ids )) (had ids)) cardIds

        new : List ( String, List String )
        new =
            cardIds
                |> List.filter (\ids -> had ids == Nothing)
                |> List.filterMap (\ids -> Maybe.map (\first -> ( first, ids )) (List.head ids))
    in
    List.foldl giveKey ( Set.empty, Dict.empty ) kept
        |> Tuple.mapFirst (Set.union (Set.fromList (Dict.values previous)))
        |> (\given -> List.foldl giveKey given new)
        |> Tuple.second


giveKey : ( String, List String ) -> ( Set String, Dict String String ) -> ( Set String, Dict String String )
giveKey ( wanted, ids ) ( taken, keys ) =
    let
        key : String
        key =
            unused taken wanted
    in
    ( Set.insert key taken
    , List.foldl (\id -> Dict.insert id key) keys ids
    )


unused : Set String -> String -> String
unused taken key =
    if Set.member key taken then
        unused taken (key ++ "'")

    else
        key


lane : List ( String, List ( String, List String ) ) -> List ( String, List Snapshot.Card ) -> List ( String, List ( String, List String ) )
lane stacks members =
    shownFirst (List.map Tuple.first stacks) (List.map Tuple.first members)
        |> List.filterMap
            (\id ->
                members
                    |> List.filter (\( member, _ ) -> member == id)
                    |> List.head
                    |> Maybe.map (\( _, cards ) -> ( id, groups (Maybe.withDefault [] (lookup id stacks)) cards ))
            )


{-| The shown groups without the cards that went, then the new cards: grouped
by topic and source in order of first appearance, the groups of a topic one
after another, each group placed in turn against the stack as it stands, joining
the last group when that has its source and topic and otherwise opening a group
at the end.
-}
groups : List ( String, List String ) -> List Snapshot.Card -> List ( String, List String )
groups shown cards =
    let
        kept : List ( String, List String )
        kept =
            shown
                |> List.map (\( source, ids ) -> ( source, List.filter (\id -> List.any (\c -> c.id == id) cards) ids ))
                |> List.filter (\( _, ids ) -> not (List.isEmpty ids))

        placed : List String
        placed =
            List.concatMap Tuple.second kept
    in
    byTopic (List.filter (\c -> not (List.member c.id placed)) cards)
        |> List.concatMap bySource
        |> List.foldl (place (topicIn cards)) kept


{-| The topic of a group, that of its first card.
-}
topicIn : List Snapshot.Card -> List String -> Maybe String
topicIn cards ids =
    cards
        |> List.filter (\c -> List.head ids == Just c.id)
        |> List.head
        |> Maybe.map .topic


place : (List String -> Maybe String) -> ( String, List String ) -> List ( String, List String ) -> List ( String, List String )
place topicOf ( source, ids ) stack =
    case List.reverse stack of
        ( lastSource, lastIds ) :: before ->
            if lastSource == source && topicOf lastIds == topicOf ids then
                List.reverse (( source, lastIds ++ ids ) :: before)

            else
                stack ++ [ ( source, ids ) ]

        [] ->
            [ ( source, ids ) ]


{-| The cards of each topic, in order of first appearance. Those without a topic
go by source instead, each where its first card came.
-}
byTopic : List Snapshot.Card -> List (List Snapshot.Card)
byTopic cards =
    let
        together : Snapshot.Card -> ( String, String )
        together c =
            if c.topic == "" then
                ( "", c.source )

            else
                ( c.topic, "" )
    in
    unique (List.map together cards)
        |> List.map (\key -> List.filter (\c -> together c == key) cards)


bySource : List Snapshot.Card -> List ( String, List String )
bySource cards =
    List.foldl
        (\c found ->
            if List.any (\( source, _ ) -> source == c.source) found then
                List.map
                    (\( source, ids ) ->
                        if source == c.source then
                            ( source, ids ++ [ c.id ] )

                        else
                            ( source, ids )
                    )
                    found

            else
                found ++ [ ( c.source, [ c.id ] ) ]
        )
        []
        cards


{-| The names already shown that are still present, then the new ones.
-}
shownFirst : List String -> List String -> List String
shownFirst shown present =
    let
        kept : List String
        kept =
            List.filter (\name -> List.member name present) shown
    in
    kept ++ List.filter (\name -> not (List.member name kept)) present


unique : List a -> List a
unique =
    List.foldl
        (\name found ->
            if List.member name found then
                found

            else
                found ++ [ name ]
        )
        []


lookup : String -> List ( String, a ) -> Maybe a
lookup key pairs =
    pairs
        |> List.filter (\( k, _ ) -> k == key)
        |> List.head
        |> Maybe.map Tuple.second
