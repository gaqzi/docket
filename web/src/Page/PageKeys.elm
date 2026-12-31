module Page.PageKeys exposing (cardKeyDecoder, choiceKeyGuard, closeOnEscape, keyDecoder)

{-| Which component of the page a key goes to, and what Escape closes first.
-}

import Backlog.BacklogSection as BacklogSection
import Html
import Html.Events
import Json.Decode as Decode exposing (Decoder)
import Kit.Keys as Keys
import Page.KeyList as KeyList
import Page.Modals as Modals
import Page.Page exposing (Model, Msg(..), threadsContext)
import Reports.Reporter as Reporter
import Sessions.StartForm as StartForm exposing (withForm)
import State.Changes.Start as Start
import Threads.LostThread as LostThread
import Threads.ThreadKeys as ThreadKeys


{-| Opens the reporter on the key left of 1 (code Backquote, whatever the
layout) or on a typed ~, opens the start form on Shift+N and toggles the key
list on ?, outside a field and, for Shift+N and ?, not on a held key; Escape asks
to close what is open, except while an answer field has the cursor and no report
box is open, when the card's Escape only leaves the field. An event without a code still decodes by its key. The dialog
of a lost thread takes every key.
-}
keyDecoder : Model -> Decoder Msg
keyDecoder model =
    case model.lost of
        Just lost ->
            Decode.map LostThreadMsg (LostThread.lostThreadKeyDecoder lost)

        Nothing ->
            unlostKeyDecoder model


unlostKeyDecoder : Model -> Decoder Msg
unlostKeyDecoder model =
    if model.screen == "backlog" && model.backlogSection.choosing /= Nothing then
        -- Outside a field and the start form, the open choices take every key.
        Decode.maybe (StartForm.outsideStartForm |> Decode.andThen (\() -> Keys.outsideFields))
            |> Decode.andThen
                (\outside ->
                    if outside == Nothing then
                        pageKeyDecoder model

                    else
                        Decode.fail "the open choices take this key"
                )

    else
        pageKeyDecoder model


pageKeyDecoder : Model -> Decoder Msg
pageKeyDecoder model =
    Keys.event
        |> Decode.andThen
            (\named ->
                case named |> Maybe.andThen (Keys.lookup Keys.Page) of
                    Just Keys.OpenReport ->
                        Keys.outsideFields |> Decode.map (\() -> ReporterMsg Reporter.ReportOpened)

                    Just Keys.StartSession ->
                        Keys.keyedOnce |> Decode.map (\() -> StartFormMsg StartForm.StartOpened)

                    Just Keys.ToggleKeyList ->
                        Keys.keyedOnce |> Decode.map (\() -> KeyListMsg KeyList.KeyListToggled)

                    Just Keys.Close ->
                        if model.threads.typing /= Nothing && model.reporter.reporter == Nothing then
                            Decode.fail "the card's Escape leaves the field"

                        else
                            Decode.succeed EscapePressed

                    _ ->
                        Decode.fail "not a page key"
            )


{-| The decoder for the keys of what has the focus: a card's on the threads, a
bead's on the backlog. It skips keys typed in fields and keys with Ctrl, Alt or
Meta held, and keys on the focused start form. The dialog of a lost thread
leaves it none.
-}
cardKeyDecoder : Model -> Decoder Msg
cardKeyDecoder model =
    StartForm.outsideStartForm
        |> Decode.andThen
            (\() ->
                case ( model.lost, model.screen ) of
                    ( Just _, _ ) ->
                        Decode.fail "the dialog takes this key"

                    ( Nothing, "board" ) ->
                        Decode.map ThreadsMsg (ThreadKeys.shownCardKeyDecoder (threadsContext model) model.threads)

                    ( Nothing, "backlog" ) ->
                        Decode.map BacklogSectionMsg
                            (case model.backlogSection.choosing of
                                Just bead ->
                                    BacklogSection.choiceKeyDecoder bead

                                Nothing ->
                                    BacklogSection.beadKeyDecoder model.priorities model.backlogSection
                            )

                    _ ->
                        Decode.fail "this screen shows no card or bead"
            )


{-| While choices are open, stops Enter and Space outside fields from also
pressing the button or link that has the browser's focus, which would open the
choices again after the key closed them.
-}
choiceKeyGuard : Model -> List (Html.Attribute Msg)
choiceKeyGuard model =
    if model.screen == "backlog" && model.backlogSection.choosing /= Nothing then
        [ Html.Events.preventDefaultOn "keydown"
            (Keys.outsideFields
                |> Decode.andThen (\() -> Decode.field "key" Decode.string)
                |> Decode.andThen
                    (\pressed ->
                        if pressed == "Enter" || pressed == " " then
                            Decode.succeed ( NoOp, True )

                        else
                            Decode.fail "the key presses nothing"
                    )
            )
        ]

    else
        []


{-| Closes the first of what is open, in the order Escape closes them, or else
the report list.
-}
closeOnEscape : Model -> Model
closeOnEscape model =
    if model.backlogSection.choosing /= Nothing then
        { model | backlogSection = BacklogSection.closeChoices model.backlogSection }

    else if model.keyList then
        { model | keyList = False }

    else if model.modals.bead /= Nothing then
        { model | modals = Modals.closeBead model.modals }

    else if model.start.form.shown then
        { model | start = withForm (Start.close model.start.form) model.start }

    else if model.reporter.reporter /= Nothing then
        { model | reporter = Reporter.closeReporter model.reporter }

    else if model.modals.file /= Nothing then
        { model | modals = Modals.closeFile model.modals }

    else if model.removing /= Nothing then
        { model | removing = Nothing }

    else
        { model | reporter = Reporter.closeList model.reporter }
