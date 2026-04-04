# Contentsquare Data Engineering Assignment: User Reconciliation

One of the main missions of **Contentsquare**'s Data Engineering team is to build data pipelines that receive, transform, store and aggregate navigation events. In order to assess your mindset on solving data streaming problems, we will ask you to build a program that is designed with the same principles you would use for building a data pipeline in production. Code structure and modularity will play a big part in the grading, please keep that in mind!

# Problem definition

You are required to build a program that has several responsibilities:
- Receive HTTP requests for collecting data sent from different sources (browsers and apps)
- Validate the collected data
- Store the data in the structure(s) of your choice
- Reconciliate users that share the same identifiers
- Aggregate the collected data to provide insightful metrics
- Receive HTTP request to query those metrics

Your program will be receiving queries made by the `generator` program that we are providing. The `generator` will continuously stream data via `POST` requests and periodically ask for metrics via `GET` requests. Your program is expected to store the data sent by `POST` and answer the `GET` requests as precisely as possible. A score will be computed to measure the precision and latency of your answers (details at the end of the subject).

To run the generator you can either run the provided executable (use the right one for your computer architecture) or you can import and run a docker image using the following command:
```
docker load -i generator-docker.tar
docker run cs/generator <other parameters here>
```

for the evaluation, we will do two tests, with the following parameters

`--frequency 100 --total 1000` (default)

and

`--frequency 1000 --total 10000`

By default, the program sends 1000 `POST` queries at a rate of 100 per second. Among these, 1 every 10 `POST` queries will be a `GET` request. Additionally, there is a probability of 1/10 for a `POST` request to be a `/update` request. Otherwise, it will be a `/collect`.
These settings can be adjusted using the following parameters:
```
--total <num> (default 1000)
--frequency <num> (default 100)
--update <num> (default 0.1)
```
(the ratio of `/metrics` requests is fixed)

After running, the generator produces a file `dataset.out` in the same directory as the program. This file contains all the `POST` and `GET` requests from the last test run.

You will need to implement 4 different endpoints:

### Data collection

Events are sent by clients via the `/collect` endpoint. These events represent what happened in **one of the sources that we are monitoring:** `webpage` or `appscreen`, and an `event` type (which can either be a display or a buy). In addition, each event has a unique `id` to identify it, and a list of `userIds` that represent some of the identifiers used for a given user (detailed in the UserId Matching section). You should always return a 200 response wihout any body. If you implement error-handling, drop the invalid messages before answering 200.

`POST /collect` with a JSON body:
```js
{
  "id": <string>,
  "source": <string, one of: [webpage,appscreen]>,
  "event": <string, one of [display,buy]>,
  "userIds" : <array of strings>
}
```
Example:
```json
POST /collect
{
  "id": "id-1234",
  "source": "webpage",
  "event": "display",
  "userIds" : ["uid-1234", "extid-88"]
}
```

Expected response:
```
Status: 200 Ok
(no body expected)
```


It is also possible to update a past event via the `/update` endpoint. This might happen in many cases, for example when there is a problem in integration with an external service. In this case the `id` must match a previously sent id and **complete** list of `userIds` is replaced by the new one. Just like the /collect endpoint, always return a 200 response without a body. You can skip invalid messages.

`POST /update` with a JSON body:
```js
{
  "id": <string>,
  "userIds" : <array of strings>
}
```
Example:
```json
POST /update
{
  "id": "id-1234",
  "userIds" : ["uid-4321", "extid-99"]
}
```

Expected response:
```
Status: 200 Ok
(no body expected)
```

### Data validation

This is the minimum set of validation to be done with the incoming data:

- id must be set
- source and event must be valid
- at least one userId should be set
- event id was already received in case of an update

Invalid data has to be dropped, but the response should still be a 200.

### UserId Matching
Each user is associated with several `userIds`, but these identifiers are not all known when a specific event is sent. This means that the set of `userIds` received for a specific event is **incomplete** and it will be your job to figure out which events belong to the same user. Here is the rule for deciding if two messages belong to the same user:

**A group of messages belonging to the same user if they share at least one `userId`**

As an example:

```
Event1 - userIds: [id1, id2, id3]
Event2 - userIds: [id3, id4]
Event3 - userIds: [id4, id5]
```

Here, all three events belong to the same user, even though _Event1_ doesn't directly share `userIds` with _Event3_. This is due to the fact that both _Event1_ and _Event3_ can be linked to _Event2_. If we call _U1_ the user that generated _Event1_, U2 the user of _Event2_ and _U3_ the user of Event3, we can see that _U1_ = _U2_ and _U3_ = _U2_. This also means that _U1_ = _U3_.

Be careful with _update_ events, past user matchings are going to be impacted by these changes. This means that you'll need to keep track of past `id` and `userIds` in order to backtrack and do the updated match.

### Metrics computation

Your program should compute global statistics based on the incoming events. Even if we don't care about statistics of an individual user, you should take in consideration the order of events coming from a single user to be able to compute metrics correctly. 

These metrics are:

- **Unique Users**: total number of unique users sending events (refer to the _UserId Matching_ section for the definition of a unique user)
- **Bounced Users**: total number of unique users who did only one `display` without any `buy`
- **Cross device Users**: total number of unique users who had events (either display or buy) from both sources

for example:
- Supposing we received following events
```json
[{"id":"ded25add-bf08-4eda-a32f-a0e7424a9369","userIds":["u1"],"source":"appscreen","event":"display"},
{"id":"cbe83fdc-4b5c-4728-9db4-bcb269f5a2e0","userIds":["u2","u22","u31","u32"],"source":"webpage","event":"display"},
{"id":"7c51900e-bb98-422c-a830-35ff0e00b8e4","userIds":["u32","u33"],"source":"appscreen","event":"buy"},
{"id":"1ae20cbb-e1bd-4843-b787-f71707c7dd6e","userIds":["u4"],"source":"webpage","event":"buy"},
{"id":"cbe83fdc-4b5c-4728-9db4-bcb269f5a2e1","userIds":["u5"], "source":"appscreen","event":"display"},
{"id":"0067fd88-511e-48bf-a944-cc743bd01f03","userIds":["u5","u51","u52"],"source":"appscreen","event":"buy"},
{"id":"565594d0-2c2e-40ed-9b1d-3f0e1a7f2eeb","userIds":["u6","u61","u62"],"source":"webpage","event":"display"},
{"id":"7fbcedc3-d47d-4aaa-9616-4b847519690c","userIds":["u7","u71","u72"],"source":"appscreen","event":"display"}]
```

- when we call `/metrics` endpoint, it is supposed to return the following result:
```json
{
  "uniqueUsers": 6,
  "bouncedUsers": 3,
  "crossDeviceUsers": 1
}
```
**explanation**:
- `u2*` and `u3*` belong to the same user as their events share the userId `u32`, and `u5*` belong to another user, we got `6` unique users: `u1, u2* + u3*, u4, u5*, u6*, u7*`
- `u1`, `u6` and `u7` had only one `display` event, which implies `3` bounced users
- `u2` (the user built from userIds u2* + u3*) had both `appscreen` and `webpage` sources, while  all other users had only one source, there is only `1` cross device user


### Metrics retrieval

Metrics are retrieved via a `GET /metrics` with no query parameters and body.

Expected response:
```js
Status: 200 Ok
{
  "uniqueUsers": integer,
  "bouncedUsers" : integer,
  "crossDeviceUsers" : integer,
}
```

As an example:
```json
{
  "uniqueUsers": 1000,
  "bouncedUsers" : 53,
  "crossDeviceUsers" : 163,
}
```
# Storage
To simplify the exercise, storage must be in-memory using standard data structures like maps and arrays. No external databases or caches are allowed, neither the use of libraries that emulate databases or caches.

Since memory is limited, you have to be smart on what to store. Memory access performance also plays a part since latency in calculating and retrieving metrics might impact your score (more about this in the Assessment section). 

# Indications
- We will be **streaming** data using your API, so be sure that the chosen architecture respect that processing paradigm
- Be mindful of the structure and modularity of your code. We expect to see different blocks representing collection, validation, aggregation etc. Don't use [spaghetti or lasagna coding](https://en.wikipedia.org/wiki/Spaghetti_code)!
- Your code will be read by a human, please make sure the code quality of your project reflects your own standards as much as possible!
- Any mainstream programming language can be used
- In order for us to be able to correctly test your exercise, you need to respect the given API contract. We provide templates with a basic HTTP server that responds to the expected endpoints in Scala, Java, Go, and Python (but feel free to create your own if you prefer) 
- You can use external libraries for the HTTP server, purely stylistic helpers, unit tests and libraries provided in the template (eg. akka-stream) but **no library for supporting the storage and algorithm**
- You should try to spend a maximum of 6 hours on this assignment, don't forget to take breaks!
- If you decide to use generative AI for some parts of the code, please explicit it on the parts that were written by the AI and be ready to explain what the code is doing

# Assessment

Your entire delivery will be carefully reviewed by some Data Engineers, the overall assessment is based on two aspects

1. the human reviews
2. the score, calculated by a judging program based on following factors:

   - the number of correct answers for all endpoints
   
     - unexpected format, technical failure or timeouts are also considered incorrect answers
     - functional correctness is expected for each HTTP request
   
   - the response duration of all requests for all endpoints
     
     - the shorter the duration is, the higher the score will be
     - there will be a pause of 1 second before each request of `/metrics` endpoint

# Expected deliverables
- source code with all the needed assets for us to build and run it
- README file containing:
  - instructions for how to build and run your program
  - explanation of your algorithm and thought process (this is really important in the grading, please don't overlook it)
- **Please do not publish your solution or the exercise on the internet.**
