module Feed.FeedSection exposing (Msg(..), feed, feedEntry, holdingFeed, reportStep, unreadEntries, update, viewFeed)

{-| The Feed section: the entries the owner has not read, and what marks one
read. It has no state of its own.
-}

import Connection.Connection as Connection
import Connection.Effect exposing (Effect(..))
import Html exposing (Html, article, button, div, p, span, text)
import Html.Attributes exposing (attribute, type_)
import Html.Events exposing (onClick)
import Html.Keyed as Keyed
import Html.Lazy
import Kit.Ports as Ports
import Kit.ReportStep as ReportStep
import Kit.RichText as RichText
import Kit.RichView as RichView exposing (LinkEvent, Links, eventLinks, fromLinkEvent, richText)
import State.Changes.Change as Change exposing (Change)
import State.Changes.Refusals as Refusals
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot exposing (Snapshot)


type Msg
    = EntryReadPressed String -- the feed entry's id


{-| What an unread entry asks for, before viewFeed turns it into the page's
message.
-}
type EntryEvent
    = Followed LinkEvent
    | ReadPressed


update : Msg -> List (Effect Msg)
update (EntryReadPressed entry) =
    [ Made (Change.draft (Change.ReadEntry entry)) ]


reportStep : Msg -> ReportStep.Step
reportStep (EntryReadPressed _) =
    ReportStep.Listed "EntryReadPressed"


{-| The entries the page shows as unread: those of the snapshot without one
whose ReadEntry is pending, or taken and not yet passed by the snapshot, or was
refused as docket no longer had it.
-}
unreadEntries : List Snapshot.Entry -> UnsentChanges.Queue -> List Snapshot.Entry
unreadEntries entries queue =
    let
        changes : List Change
        changes =
            UnsentChanges.unshown queue

        isUnread : Snapshot.Entry -> Bool
        isUnread entry =
            not (List.any (\c -> c.action == Change.ReadEntry entry.id) changes)
                && (Refusals.why (Change.OnEntry entry.id) (UnsentChanges.refusals queue) /= Just (Refusals.unknownEntry entry.id))
    in
    List.filter isUnread entries


{-| The command, after one that has the shell hold the feed's place when the
entries the page shows as unread are other ones than before.
-}
holdingFeed : ( Snapshot, UnsentChanges.Queue ) -> ( Snapshot, UnsentChanges.Queue ) -> Cmd msg -> Cmd msg
holdingFeed before after cmd =
    let
        ids : ( Snapshot, UnsentChanges.Queue ) -> List String
        ids ( board, sync ) =
            List.map .id (unreadEntries board.feed sync)
    in
    if ids before == ids after then
        cmd

    else
        Cmd.batch [ Ports.holdFeed (), cmd ]


{-| The unread entries of the feed; nothing before the page has a snapshot.
-}
viewFeed :
    { toMsg : Msg -> msg
    , onBead : String -> String -> msg
    , onBeadHover : String -> String -> RichView.Anchor -> msg
    , onBeadLeave : msg
    , onFile : msg -- what a link to a file sends, which does nothing
    , arrived : Bool
    , board : Snapshot
    , sync : UnsentChanges.Queue
    , connection : Connection.State
    }
    -> Html msg
viewFeed config =
    if config.arrived then
        feed
            (unreadEntries config.board.feed config.sync
                |> List.map
                    (\entry ->
                        let
                            links : Links msg
                            links =
                                { prefixes = config.board.prefixes
                                , onBead = \id -> config.onBead id entry.project
                                , onBeadHover = \id anchor -> config.onBeadHover id entry.project anchor
                                , onBeadLeave = config.onBeadLeave
                                , project = entry.project
                                , onFile = \_ _ -> config.onFile
                                , linkFiles = False
                                }
                        in
                        ( entry.id
                        , Html.map (fromEntryEvent links (config.toMsg (EntryReadPressed entry.id)))
                            (lazyFeedEntry
                                links.prefixes
                                (Connection.timeOrDate config.connection entry.at)
                                (Refusals.why (Change.OnEntry entry.id) (UnsentChanges.refusals config.sync))
                                entry
                            )
                        )
                    )
            )

    else
        text ""


fromEntryEvent : Links msg -> msg -> EntryEvent -> msg
fromEntryEvent links onRead event =
    case event of
        Followed followed ->
            fromLinkEvent links followed

        ReadPressed ->
            onRead


lazyFeedEntry : List String -> String -> Maybe String -> Snapshot.Entry -> Html EntryEvent
lazyFeedEntry =
    Html.Lazy.lazy4 (\prefixes time refused entry -> viewFeedEntry prefixes time refused entry)


viewFeedEntry : List String -> String -> Maybe String -> Snapshot.Entry -> Html EntryEvent
viewFeedEntry prefixes time refused entry =
    let
        links : Links LinkEvent
        links =
            eventLinks prefixes entry.project
    in
    feedEntry
        { links = { links | linkFiles = False }
        , title = entry.title
        , titleDoc = entry.titleDoc
        , session =
            if entry.name == "" then
                String.left 8 entry.session

            else
                entry.name
        , project = entry.projectName
        , time = time
        , doc = entry.doc
        , refused = refused
        }


{-| The Feed section: the given entries under their ids, or that there is
nothing to read.
-}
feed : List ( String, Html msg ) -> Html msg
feed entries =
    let
        ( state, shown ) =
            if List.isEmpty entries then
                ( "empty", [ ( "nothing", p [] [ text "Nothing to read" ] ) ] )

            else
                ( "default", entries )
    in
    Keyed.node "section" [ attribute "data-piece" "feed", attribute "data-state" state ] shown


{-| An unread entry of the feed: its title, who posted it and when, its text, why
docket refused to mark it read, and "Mark read".
-}
feedEntry :
    { links : Links LinkEvent
    , title : String
    , titleDoc : RichText.Doc
    , session : String
    , project : String
    , time : String
    , doc : RichText.Doc
    , refused : Maybe String
    }
    -> Html EntryEvent
feedEntry config =
    article [ attribute "data-piece" "feed-entry", attribute "data-state" "default" ]
        [ div [ attribute "data-part" "title" ] [ Html.map Followed (richText config.links config.titleDoc) ]
        , div [ attribute "data-part" "about" ]
            (List.map (\said -> span [] [ text said ])
                (List.filter (\said -> said /= "") [ config.session, config.project, config.time ])
            )
        , Html.map Followed (richText config.links config.doc)
        , case config.refused of
            Just why ->
                div [ attribute "data-part" "refused" ] [ text ("Not sent: " ++ why) ]

            Nothing ->
                text ""
        , button
            [ attribute "data-part" "mark-read"
            , type_ "button"
            , attribute "aria-label" ("Mark read " ++ config.title)
            , onClick ReadPressed
            ]
            [ text "Mark read" ]
        ]
