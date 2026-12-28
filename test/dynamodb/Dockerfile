FROM amazon/aws-cli:latest AS awscli
FROM amazon/dynamodb-local:latest

USER root
COPY --from=awscli /usr/local/aws-cli /usr/local/aws-cli
RUN ln -s /usr/local/aws-cli/v2/current/bin/aws /usr/local/bin/aws
USER dynamodblocal
